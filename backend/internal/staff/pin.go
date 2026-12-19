package staff

import (
	"context"
	"net/http"
	"time"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
)

const (
	maxPINFailures = 5
	pinLockFor     = 5 * time.Minute
)

var (
	errPIN       = httpx.NewError(http.StatusUnauthorized, "invalid_pin", "wrong PIN")
	errPINLocked = httpx.NewError(http.StatusTooManyRequests, "pin_locked", "too many wrong PINs on this phone; wait 5 minutes")
	errNoPIN     = httpx.NewError(http.StatusConflict, "no_pin", "this person has no PIN yet; sign in with email and password")
)

// People lists who may work at this phone's outlet: the names on the
// "Siapa yang bertugas?" screen.
func (s *Service) People(ctx context.Context) ([]Person, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return nil, httpx.ErrUnauthorized
	}
	return s.accounts.PeopleAt(ctx, dev.BusinessID, dev.OutletID)
}

type PINLogin struct {
	UserID string `json:"user_id"`
	PIN    string `json:"pin"`
}

// PinLogin switches the person on a phone already set up for the outlet.
// Five wrong PINs lock PIN entry on this phone for 5 minutes. Any open
// shift stays open.
func (s *Service) PinLogin(ctx context.Context, in PINLogin) (LoginResult, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return LoginResult{}, httpx.ErrUnauthorized
	}
	var lockedUntil *time.Time
	_ = s.pool.QueryRow(ctx, `select locked_until from staff.pin_lock where device_id = $1`, dev.ID).Scan(&lockedUntil)
	if lockedUntil != nil && time.Now().Before(*lockedUntil) {
		return LoginResult{}, errPINLocked
	}
	people, err := s.accounts.PeopleAt(ctx, dev.BusinessID, dev.OutletID)
	if err != nil {
		return LoginResult{}, err
	}
	var who *Person
	for i := range people {
		if people[i].UserID == in.UserID {
			who = &people[i]
		}
	}
	if who == nil {
		return LoginResult{}, httpx.NewError(http.StatusForbidden, "no_outlet", "this person does not work at this outlet")
	}
	if !who.HasPIN {
		return LoginResult{}, errNoPIN
	}
	ok, err = s.accounts.MatchPIN(ctx, who.UserID, in.PIN)
	if err != nil {
		return LoginResult{}, err
	}
	if !ok {
		var failures int
		_ = s.pool.QueryRow(ctx, `
			insert into staff.pin_lock (device_id, failures) values ($1, 1)
			on conflict (device_id) do update set failures = staff.pin_lock.failures + 1
			returning failures`, dev.ID).Scan(&failures)
		if failures >= maxPINFailures {
			_, _ = s.pool.Exec(ctx, `update staff.pin_lock set failures = 0, locked_until = $2 where device_id = $1`, dev.ID, time.Now().Add(pinLockFor))
			logx.Ctx(ctx).Warn().Str("device_id", dev.ID).Msg("PIN entry locked after repeated failures")
			return LoginResult{}, errPINLocked
		}
		return LoginResult{}, errPIN
	}
	_, _ = s.pool.Exec(ctx, `delete from staff.pin_lock where device_id = $1`, dev.ID)
	r := LoginResult{Name: who.Name, BusinessID: dev.BusinessID, OutletID: dev.OutletID, DeviceID: dev.ID, Role: who.Role, HasPIN: true}
	if r.MemberID, err = s.ensureProfile(ctx, dev.BusinessID, who.UserID, who.Name); err != nil {
		return LoginResult{}, err
	}
	if r.StaffToken, err = s.startSession(ctx, r.MemberID, r.BusinessID, r.OutletID, r.DeviceID, r.Role); err != nil {
		return LoginResult{}, err
	}
	return r, nil
}

// SetMyPIN sets the PIN of the signed-in person ("Buat PIN").
func (s *Service) SetMyPIN(ctx context.Context, pin string) error {
	c, ok := access.CashierFrom(ctx)
	if !ok {
		return access.ErrNoCashier
	}
	var userID string
	err := s.pool.QueryRow(ctx, `select coalesce(user_id, '') from staff.member where id = $1`, c.MemberID).Scan(&userID)
	if db.IsNoRows(err) || userID == "" {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return s.accounts.SetPIN(ctx, userID, pin)
}
