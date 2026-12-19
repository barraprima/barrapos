// Package staff owns the POS side of people: their POS profile, sessions
// on a device, and shifts. Accounts, passwords and roles live in the
// identity module; any role may use the POS within its outlet scope.
package staff

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// CashTotals is implemented by the ledger module.
type CashTotals interface {
	CashInShift(ctx context.Context, shiftID string) (int64, error)
	PettyInShift(ctx context.Context, shiftID string) (in, out int64, err error)
}

// OpenBills is implemented by the orders module.
type OpenBills interface {
	OpenBillCount(ctx context.Context, outletID string) (int, error)
}

type Service struct {
	pool     *pgxpool.Pool
	bills    OpenBills
	cash     CashTotals
	devices  DeviceRegistrar
	accounts Accounts
	names    OutletNames
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// SetCashTotals breaks the staff <-> ledger construction cycle.
func (s *Service) SetCashTotals(c CashTotals) { s.cash = c }

// SetOpenBills lets shift close check for unpaid bills.
func (s *Service) SetOpenBills(b OpenBills) { s.bills = b }

// Profile is the POS profile of an account in one business. Shifts and
// ledger entries point to its id.
type Profile struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

// Profiles lists POS profiles of the business (names for reports).
func (s *Service) Profiles(ctx context.Context) ([]Profile, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `select id, coalesce(user_id, ''), name, created_at from staff.member
		where business_id = $1 order by name`, sc.BusinessID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Profile])
}

// ensureProfile returns the account's POS profile, creating it on first
// login and keeping the name in step with the account.
func (s *Service) ensureProfile(ctx context.Context, businessID, userID, name string) (string, error) {
	id := ids.New("stf")
	err := s.pool.QueryRow(ctx, `
		insert into staff.member (id, business_id, user_id, name) values ($1, $2, $3, $4)
		on conflict (business_id, user_id) where user_id is not null do update set name = excluded.name, active = true
		returning id`, id, businessID, userID, name).Scan(&id)
	return id, err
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
		select s.id, s.member_id, coalesce(m.user_id, ''), m.name, s.role from staff.session s join staff.member m on m.id = s.member_id
		where s.token_hash = $1 and s.device_id = $2 and s.ended_at is null and m.active`, sum[:], dev.ID).
		Scan(&c.SessionID, &c.MemberID, &c.UserID, &c.Name, &c.Role)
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

// OnAccessChanged ends the person's POS sessions (password reset,
// disabled, moved outlets). They log in again with what they have now.
func (s *Service) OnAccessChanged(ctx context.Context, tx pgx.Tx, e contracts.AccessChanged) error {
	_, err := tx.Exec(ctx, `
		update staff.session set ended_at = now()
		where ended_at is null and member_id in (
			select id from staff.member where user_id = $1 and ($2 = '' or business_id = $2))`, e.UserID, e.BusinessID)
	return err
}
