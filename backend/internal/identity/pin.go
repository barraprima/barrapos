package identity

import (
	"context"
	"crypto/subtle"
	"slices"

	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// checkPIN accepts 4 to 6 digits.
func checkPIN(pin string) error {
	if len(pin) < 4 || len(pin) > 6 {
		return httpx.BadRequest("PIN must be 4 to 6 digits")
	}
	for _, r := range pin {
		if r < '0' || r > '9' {
			return httpx.BadRequest("PIN must be 4 to 6 digits")
		}
	}
	return nil
}

// SetPIN sets the account's PIN for quick switching on a set-up phone.
func (s *Service) SetPIN(ctx context.Context, userID, pin string) error {
	if err := checkPIN(pin); err != nil {
		return err
	}
	salt, hash, err := hashPassword(pin)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `update identity.user_account set pin_hash = $2, pin_salt = $3 where id = $1`, userID, hash, salt)
	return err
}

// MatchPIN reports whether the PIN is the account's. No PIN set: false.
func (s *Service) MatchPIN(ctx context.Context, userID, pin string) (bool, error) {
	var hash, salt []byte
	err := s.pool.QueryRow(ctx, `select pin_hash, pin_salt from identity.user_account where id = $1`, userID).Scan(&hash, &salt)
	if err != nil {
		return false, err
	}
	if hash == nil || checkPIN(pin) != nil {
		return false, nil
	}
	return subtle.ConstantTimeCompare(hash, passwordHash(pin, salt)) == 1, nil
}

// HasPIN reports whether the account has a PIN.
func (s *Service) HasPIN(ctx context.Context, userID string) (bool, error) {
	var has bool
	err := s.pool.QueryRow(ctx, `select pin_hash is not null from identity.user_account where id = $1`, userID).Scan(&has)
	return has, err
}

// Person is someone who may use the POS at an outlet.
type Person struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	HasPIN bool   `json:"has_pin"`
}

// PeopleAt lists active members whose scope covers the outlet: the names
// on the "Siapa yang bertugas?" screen.
func (s *Service) PeopleAt(ctx context.Context, businessID, outletID string) ([]Person, error) {
	ms, err := s.listMembers(ctx, `where m.business_id = $1 and m.disabled_at is null`, businessID)
	if err != nil {
		return nil, err
	}
	out := []Person{}
	for _, m := range ms {
		sc, err := s.scopeOf(ctx, m.UserID, businessID, m)
		if err != nil {
			return nil, err
		}
		if !sc.AllOutlets && !slices.Contains(sc.OutletIDs, outletID) {
			continue
		}
		has, err := s.HasPIN(ctx, m.UserID)
		if err != nil {
			return nil, err
		}
		name := m.Name
		if name == "" {
			name = m.Email
		}
		if name == "" {
			name = m.Phone
		}
		out = append(out, Person{UserID: m.UserID, Name: name, Role: m.Role, HasPIN: has})
	}
	return out, nil
}
