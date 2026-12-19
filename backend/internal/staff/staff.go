// Package staff owns cashiers: their PINs, sign-in on a device, and shifts.
package staff

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
)

const (
	maxPINFailures = 5
	pinLockFor     = 5 * time.Minute
)

var pinRe = regexp.MustCompile(`^\d{4,6}$`)

// OutletValidator is implemented by the tenant module.
type OutletValidator interface {
	ValidateScope(ctx context.Context, businessID string, groupIDs, outletIDs []string) error
}

// CashTotals is implemented by the ledger module.
type CashTotals interface {
	CashInShift(ctx context.Context, shiftID string) (int64, error)
}

type Service struct {
	pool    *pgxpool.Pool
	outlets OutletValidator
	cash    CashTotals
	devices DeviceRegistrar
	names   OutletNames
}

func NewService(pool *pgxpool.Pool, outlets OutletValidator) *Service {
	return &Service{pool: pool, outlets: outlets}
}

// SetCashTotals breaks the staff <-> ledger construction cycle.
func (s *Service) SetCashTotals(c CashTotals) { s.cash = c }

type Member struct {
	ID         string    `json:"id"`
	BusinessID string    `json:"business_id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	OutletIDs  []string  `json:"outlet_ids"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
}

// NewMember is a cashier created in the portal. Email and password are
// how the cashier logs in on the app; a PIN is optional (older devices).
type NewMember struct {
	Name      string   `json:"name"`
	Email     string   `json:"email"`
	Password  string   `json:"password"`
	PIN       string   `json:"pin"`
	OutletIDs []string `json:"outlet_ids"`
}

// CreateMember adds a cashier. Managers may only assign their own outlets.
func (s *Service) CreateMember(ctx context.Context, in NewMember) (Member, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return Member{}, err
	}
	if in.Name == "" || len(in.OutletIDs) == 0 {
		return Member{}, httpx.BadRequest("name and outlet_ids are required")
	}
	in.Email = normEmail(in.Email)
	if in.Email == "" && in.PIN == "" {
		return Member{}, httpx.BadRequest("email and password are required")
	}
	if in.Email != "" && !validEmail(in.Email) {
		return Member{}, httpx.BadRequest("email is not valid")
	}
	if in.Email != "" && len(in.Password) < minPasswordLen {
		return Member{}, httpx.BadRequest("password must be at least 8 characters")
	}
	if in.PIN != "" && !pinRe.MatchString(in.PIN) {
		return Member{}, httpx.BadRequest("pin must be 4 to 6 digits")
	}
	for _, o := range in.OutletIDs {
		if !sc.Allows(o) {
			return Member{}, access.ErrForbidden
		}
	}
	if err := s.outlets.ValidateScope(ctx, sc.BusinessID, nil, in.OutletIDs); err != nil {
		return Member{}, err
	}
	var pinH, pinS, pwH, pwS []byte
	if in.PIN != "" {
		if pinS, pinH, err = hashPIN(in.PIN); err != nil {
			return Member{}, err
		}
	}
	if in.Email != "" {
		if pwS, pwH, err = hashPassword(in.Password); err != nil {
			return Member{}, err
		}
	}
	m := Member{ID: ids.New("stf"), BusinessID: sc.BusinessID, Name: in.Name, Email: in.Email, OutletIDs: in.OutletIDs, Active: true}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `insert into staff.member (id, business_id, name, pin_hash, pin_salt, email, password_hash, password_salt)
			values ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8) returning created_at`,
			m.ID, m.BusinessID, m.Name, pinH, pinS, m.Email, pwH, pwS).Scan(&m.CreatedAt); err != nil {
			return emailConflict(err)
		}
		_, err := tx.Exec(ctx, `insert into staff.member_outlet (member_id, outlet_id) select $1, unnest($2::text[]) on conflict do nothing`, m.ID, in.OutletIDs)
		return err
	})
	return m, err
}

// ListMembers lists cashiers that work at outlets in scope.
func (s *Service) ListMembers(ctx context.Context) ([]Member, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		select m.id, m.business_id, m.name, coalesce(m.email, ''), array_agg(mo.outlet_id order by mo.outlet_id), m.active, m.created_at
		from staff.member m join staff.member_outlet mo on mo.member_id = m.id
		where m.business_id = $1 and ($2::text[] is null or mo.outlet_id = any($2))
		group by m.id order by m.name`, sc.BusinessID, sc.OutletFilter())
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Member])
}

// Roster is what the device shows on the "who is working" screen.
type Roster struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *Service) RosterForOutlet(ctx context.Context, outletID string) ([]Roster, error) {
	rows, err := s.pool.Query(ctx, `
		select m.id, m.name from staff.member m join staff.member_outlet mo on mo.member_id = m.id
		where mo.outlet_id = $1 and m.active order by m.name`, outletID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Roster])
}

var (
	errPIN    = httpx.NewError(http.StatusUnauthorized, "invalid_pin", "wrong PIN")
	errLocked = httpx.NewError(http.StatusTooManyRequests, "pin_locked", "too many wrong PINs; wait 5 minutes")
)

type SignedIn struct {
	Token    string `json:"staff_token"`
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
}

// SignIn checks a cashier's PIN on a device. The cashier must be assigned
// to the device's outlet. Failures lock PIN entry on that device.
func (s *Service) SignIn(ctx context.Context, memberID, pin string) (SignedIn, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return SignedIn{}, httpx.ErrUnauthorized
	}
	var lockedUntil *time.Time
	_ = s.pool.QueryRow(ctx, `select locked_until from staff.device_lock where device_id = $1`, dev.ID).Scan(&lockedUntil)
	if lockedUntil != nil && time.Now().Before(*lockedUntil) {
		return SignedIn{}, errLocked
	}

	var name string
	var hash, salt []byte
	err := s.pool.QueryRow(ctx, `
		select m.name, m.pin_hash, m.pin_salt from staff.member m
		join staff.member_outlet mo on mo.member_id = m.id and mo.outlet_id = $2
		where m.id = $1 and m.active`, memberID, dev.OutletID).Scan(&name, &hash, &salt)
	if err != nil || subtle.ConstantTimeCompare(hash, pinHash(pin, salt)) != 1 {
		var failures int
		_ = s.pool.QueryRow(ctx, `
			insert into staff.device_lock (device_id, failures) values ($1, 1)
			on conflict (device_id) do update set failures = staff.device_lock.failures + 1
			returning failures`, dev.ID).Scan(&failures)
		if failures >= maxPINFailures {
			_, _ = s.pool.Exec(ctx, `update staff.device_lock set failures = 0, locked_until = $2 where device_id = $1`, dev.ID, time.Now().Add(pinLockFor))
			logx.Ctx(ctx).Warn().Str("device_id", dev.ID).Msg("PIN entry locked after repeated failures")
		}
		return SignedIn{}, errPIN
	}
	_, _ = s.pool.Exec(ctx, `delete from staff.device_lock where device_id = $1`, dev.ID)

	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return SignedIn{}, err
	}
	token := "sts_" + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		// One cashier at a time per device.
		if _, err := tx.Exec(ctx, `update staff.session set ended_at = now() where device_id = $1 and ended_at is null`, dev.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into staff.session (id, token_hash, member_id, business_id, outlet_id, device_id) values ($1, $2, $3, $4, $5, $6)`,
			ids.New("sss"), sum[:], memberID, dev.BusinessID, dev.OutletID, dev.ID)
		return err
	})
	return SignedIn{Token: token, MemberID: memberID, Name: name}, err
}

// Authenticate resolves the X-Staff-Token header for this device.
func (s *Service) Authenticate(ctx context.Context, token string) (access.Cashier, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok || token == "" {
		return access.Cashier{}, access.ErrNoCashier
	}
	sum := sha256.Sum256([]byte(token))
	var c access.Cashier
	err := s.pool.QueryRow(ctx, `
		select s.id, s.member_id, m.name from staff.session s join staff.member m on m.id = s.member_id
		where s.token_hash = $1 and s.device_id = $2 and s.ended_at is null and m.active`, sum[:], dev.ID).
		Scan(&c.SessionID, &c.MemberID, &c.Name)
	if err != nil {
		return access.Cashier{}, access.ErrNoCashier
	}
	return c, nil
}

// SignOut ends the cashier session on this device.
func (s *Service) SignOut(ctx context.Context) error {
	c, ok := access.CashierFrom(ctx)
	if !ok {
		return nil
	}
	_, err := s.pool.Exec(ctx, `update staff.session set ended_at = now() where id = $1`, c.SessionID)
	return err
}

func hashPIN(pin string) (salt, hash []byte, err error) {
	salt = make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return nil, nil, err
	}
	return salt, pinHash(pin, salt), nil
}

func pinHash(pin string, salt []byte) []byte {
	return argon2.IDKey([]byte(pin), salt, 1, 32*1024, 2, 32)
}
