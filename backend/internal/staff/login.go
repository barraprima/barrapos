package staff

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
)

const (
	minPasswordLen   = 8
	maxLoginFailures = 5
	loginLockFor     = 5 * time.Minute
)

var (
	errLogin       = httpx.NewError(http.StatusUnauthorized, "invalid_login", "wrong email or password")
	errLoginLocked = httpx.NewError(http.StatusTooManyRequests, "login_locked", "too many wrong passwords; wait 5 minutes")
	errNoOutlet    = httpx.NewError(http.StatusForbidden, "no_outlet", "this cashier is not assigned to an outlet")
)

// DeviceRegistrar is implemented by the device module.
type DeviceRegistrar interface {
	EnsureForInstall(ctx context.Context, businessID, outletID, installID, name string) (deviceID, refreshToken string, err error)
}

// OutletNames is implemented by the tenant module.
type OutletNames interface {
	OutletName(ctx context.Context, id string) (string, error)
}

// SetLoginDeps wires the modules the app login needs.
func (s *Service) SetLoginDeps(d DeviceRegistrar, n OutletNames) { s.devices, s.names = d, n }

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func validEmail(e string) bool {
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e && strings.Contains(e, "@")
}

func hashPassword(pw string) (salt, hash []byte, err error) {
	salt = make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return nil, nil, err
	}
	return salt, pinHash(pw, salt), nil // same argon2id parameters as the PIN
}

type LoginRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	OutletID   string `json:"outlet_id"` // needed when the cashier works at several outlets
	InstallID  string `json:"install_id"`
	DeviceName string `json:"device_name"`
}

type OutletChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type LoginResult struct {
	StaffToken   string `json:"staff_token"`
	MemberID     string `json:"member_id"`
	Name         string `json:"name"`
	BusinessID   string `json:"business_id"`
	OutletID     string `json:"outlet_id"`
	DeviceID     string `json:"device_id"`
	RefreshToken string `json:"refresh_token"`
}

// ChooseOutlet is returned (409) when the cashier must pick an outlet.
type ChooseOutlet struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Outlets []OutletChoice `json:"outlets"`
}

func (c *ChooseOutlet) Error() string { return c.Code }

// Login checks a cashier's email and password, registers this phone at
// the cashier's outlet when needed, and starts the cashier session.
func (s *Service) Login(ctx context.Context, in LoginRequest) (LoginResult, error) {
	email := normEmail(in.Email)
	if email == "" || in.Password == "" {
		return LoginResult{}, httpx.BadRequest("email and password are required")
	}
	var lockedUntil *time.Time
	_ = s.pool.QueryRow(ctx, `select locked_until from staff.login_lock where email = $1`, email).Scan(&lockedUntil)
	if lockedUntil != nil && time.Now().Before(*lockedUntil) {
		return LoginResult{}, errLoginLocked
	}

	var (
		r          LoginResult
		hash, salt []byte
	)
	err := s.pool.QueryRow(ctx, `
		select id, business_id, name, password_hash, password_salt from staff.member
		where lower(email) = $1 and active and password_hash is not null`, email).
		Scan(&r.MemberID, &r.BusinessID, &r.Name, &hash, &salt)
	if err != nil {
		salt = make([]byte, 16) // same work for unknown emails
		hash = nil
	}
	ok := subtle.ConstantTimeCompare(hash, pinHash(in.Password, salt)) == 1 && err == nil
	if !ok {
		var failures int
		_ = s.pool.QueryRow(ctx, `
			insert into staff.login_lock (email, failures) values ($1, 1)
			on conflict (email) do update set failures = staff.login_lock.failures + 1
			returning failures`, email).Scan(&failures)
		if failures >= maxLoginFailures {
			_, _ = s.pool.Exec(ctx, `update staff.login_lock set failures = 0, locked_until = $2 where email = $1`, email, time.Now().Add(loginLockFor))
			logx.Ctx(ctx).Warn().Msg("cashier login locked after repeated failures")
		}
		return LoginResult{}, errLogin
	}
	_, _ = s.pool.Exec(ctx, `delete from staff.login_lock where email = $1`, email)

	rows, err := s.pool.Query(ctx, `select outlet_id from staff.member_outlet where member_id = $1 order by outlet_id`, r.MemberID)
	if err != nil {
		return LoginResult{}, err
	}
	outlets, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return LoginResult{}, err
	}
	switch {
	case len(outlets) == 0:
		return LoginResult{}, errNoOutlet
	case in.OutletID != "":
		found := false
		for _, o := range outlets {
			found = found || o == in.OutletID
		}
		if !found {
			return LoginResult{}, errNoOutlet
		}
		r.OutletID = in.OutletID
	case len(outlets) == 1:
		r.OutletID = outlets[0]
	default:
		choice := &ChooseOutlet{Code: "choose_outlet", Message: "pick the outlet you work at today"}
		for _, o := range outlets {
			name, _ := s.names.OutletName(ctx, o)
			choice.Outlets = append(choice.Outlets, OutletChoice{ID: o, Name: name})
		}
		return LoginResult{}, choice
	}

	r.DeviceID, r.RefreshToken, err = s.devices.EnsureForInstall(ctx, r.BusinessID, r.OutletID, in.InstallID, in.DeviceName)
	if err != nil {
		return LoginResult{}, err
	}
	r.StaffToken, err = s.startSession(ctx, r.MemberID, r.BusinessID, r.OutletID, r.DeviceID)
	if err != nil {
		return LoginResult{}, err
	}
	logx.Ctx(ctx).Info().Str("member_id", r.MemberID).Str("device_id", r.DeviceID).Str("outlet_id", r.OutletID).Msg("cashier logged in")
	return r, nil
}

// startSession ends any cashier session on the device and opens a new one.
func (s *Service) startSession(ctx context.Context, memberID, businessID, outletID, deviceID string) (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := "sts_" + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update staff.session set ended_at = now() where device_id = $1 and ended_at is null`, deviceID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into staff.session (id, token_hash, member_id, business_id, outlet_id, device_id) values ($1, $2, $3, $4, $5, $6)`,
			ids.New("sss"), sum[:], memberID, businessID, outletID, deviceID)
		return err
	})
	return token, err
}

// MemberUpdate changes a cashier from the portal. Empty fields are kept.
type MemberUpdate struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Active   *bool  `json:"active"`
}

// UpdateMember lets the owner or a manager of the cashier's outlets change
// name, email, password or active. Deactivating ends the cashier's sessions.
func (s *Service) UpdateMember(ctx context.Context, memberID string, in MemberUpdate) error {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(ctx, `select mo.outlet_id from staff.member m join staff.member_outlet mo on mo.member_id = m.id
		where m.id = $1 and m.business_id = $2`, memberID, sc.BusinessID)
	if err != nil {
		return err
	}
	outlets, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if len(outlets) == 0 {
		return httpx.ErrNotFound
	}
	for _, o := range outlets {
		if !sc.Allows(o) {
			return access.ErrForbidden
		}
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if n := strings.TrimSpace(in.Name); n != "" {
			if _, err := tx.Exec(ctx, `update staff.member set name = $2 where id = $1`, memberID, n); err != nil {
				return err
			}
		}
		if in.Email != "" {
			e := normEmail(in.Email)
			if !validEmail(e) {
				return httpx.BadRequest("email is not valid")
			}
			if _, err := tx.Exec(ctx, `update staff.member set email = $2 where id = $1`, memberID, e); err != nil {
				return emailConflict(err)
			}
		}
		if in.Password != "" {
			if len(in.Password) < minPasswordLen {
				return httpx.BadRequest("password must be at least 8 characters")
			}
			salt, hash, err := hashPassword(in.Password)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update staff.member set password_hash = $2, password_salt = $3 where id = $1`, memberID, hash, salt); err != nil {
				return err
			}
			// A new password logs the cashier out everywhere.
			if _, err := tx.Exec(ctx, `update staff.session set ended_at = now() where member_id = $1 and ended_at is null`, memberID); err != nil {
				return err
			}
		}
		if in.Active != nil {
			if _, err := tx.Exec(ctx, `update staff.member set active = $2 where id = $1`, memberID, *in.Active); err != nil {
				return err
			}
			if !*in.Active {
				_, err := tx.Exec(ctx, `update staff.session set ended_at = now() where member_id = $1 and ended_at is null`, memberID)
				return err
			}
		}
		return nil
	})
}

func emailConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return httpx.NewError(http.StatusConflict, "email_taken", "this email is already used by another cashier")
	}
	return err
}
