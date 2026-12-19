package staff

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
)

var errNoOutlet = httpx.NewError(http.StatusForbidden, "no_outlet", "this account has no outlet to work at")

// DeviceRegistrar is implemented by the device module.
type DeviceRegistrar interface {
	EnsureForInstall(ctx context.Context, businessID, outletID, installID, name string) (deviceID, refreshToken string, err error)
}

// Grant is where an account may use the POS (one per business).
type Grant struct {
	BusinessID string
	Role       string
	OutletIDs  []string
}

// Accounts is implemented by the identity module.
type Accounts interface {
	CheckPassword(ctx context.Context, email, password string) (userID, name string, err error)
	POSGrants(ctx context.Context, userID string) ([]Grant, error)
	PeopleAt(ctx context.Context, businessID, outletID string) ([]Person, error)
	MatchPIN(ctx context.Context, userID, pin string) (bool, error)
	SetPIN(ctx context.Context, userID, pin string) error
	HasPIN(ctx context.Context, userID string) (bool, error)
}

// Person is someone who may use the POS at an outlet.
type Person struct {
	UserID string `json:"user_id"`
	Name   string `json:"name"`
	Role   string `json:"role"`
	HasPIN bool   `json:"has_pin"`
}

// OutletNames is implemented by the tenant module: "Kopi Senja · Tebet".
type OutletNames interface {
	OutletLabel(ctx context.Context, id string) (string, error)
}

// SetLoginDeps wires the modules the POS login needs.
func (s *Service) SetLoginDeps(d DeviceRegistrar, a Accounts, n OutletNames) {
	s.devices, s.accounts, s.names = d, a, n
}

type LoginRequest struct {
	Email      string `json:"email"`
	Password   string `json:"password"`
	OutletID   string `json:"outlet_id"` // needed when the account may work at several outlets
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
	RefreshToken string `json:"refresh_token,omitempty"`
	Role         string `json:"role"`
	HasPIN       bool   `json:"has_pin"`
}

// ChooseOutlet is returned (409) when the account must pick an outlet.
type ChooseOutlet struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Outlets []OutletChoice `json:"outlets"`
}

func (c *ChooseOutlet) Error() string { return c.Code }

// Login signs an account in on the POS with the same email and password
// as the portal: cashiers, managers and owners alike, within their
// outlets. The phone gets a device at that outlet, and a cashier session
// starts.
func (s *Service) Login(ctx context.Context, in LoginRequest) (LoginResult, error) {
	userID, name, err := s.accounts.CheckPassword(ctx, in.Email, in.Password)
	if err != nil {
		return LoginResult{}, err
	}
	grants, err := s.accounts.POSGrants(ctx, userID)
	if err != nil {
		return LoginResult{}, err
	}
	type place struct{ business, outlet, role string }
	var places []place
	for _, g := range grants {
		for _, o := range g.OutletIDs {
			places = append(places, place{g.BusinessID, o, g.Role})
		}
	}
	var r LoginResult
	switch {
	case len(places) == 0:
		return LoginResult{}, errNoOutlet
	case in.OutletID != "":
		for _, p := range places {
			if p.outlet == in.OutletID {
				r.BusinessID, r.OutletID, r.Role = p.business, p.outlet, p.role
			}
		}
		if r.OutletID == "" {
			return LoginResult{}, errNoOutlet
		}
	case len(places) == 1:
		r.BusinessID, r.OutletID, r.Role = places[0].business, places[0].outlet, places[0].role
	default:
		choice := &ChooseOutlet{Code: "choose_outlet", Message: "pick the outlet you work at today"}
		for _, p := range places {
			label, _ := s.names.OutletLabel(ctx, p.outlet)
			choice.Outlets = append(choice.Outlets, OutletChoice{ID: p.outlet, Name: label})
		}
		return LoginResult{}, choice
	}
	if name == "" {
		name = in.Email
	}
	r.Name = name
	if r.MemberID, err = s.ensureProfile(ctx, r.BusinessID, userID, name); err != nil {
		return LoginResult{}, err
	}
	r.DeviceID, r.RefreshToken, err = s.devices.EnsureForInstall(ctx, r.BusinessID, r.OutletID, in.InstallID, in.DeviceName)
	if err != nil {
		return LoginResult{}, err
	}
	if r.StaffToken, err = s.startSession(ctx, r.MemberID, r.BusinessID, r.OutletID, r.DeviceID, r.Role); err != nil {
		return LoginResult{}, err
	}
	if r.HasPIN, err = s.accounts.HasPIN(ctx, userID); err != nil {
		return LoginResult{}, err
	}
	logx.Ctx(ctx).Info().Str("user_id", userID).Str("device_id", r.DeviceID).Str("outlet_id", r.OutletID).Msg("POS login")
	return r, nil
}

// startSession ends any cashier session on the device and opens a new one.
func (s *Service) startSession(ctx context.Context, memberID, businessID, outletID, deviceID, role string) (string, error) {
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
		_, err := tx.Exec(ctx, `insert into staff.session (id, token_hash, member_id, business_id, outlet_id, device_id, role) values ($1, $2, $3, $4, $5, $6, $7)`,
			ids.New("sss"), sum[:], memberID, businessID, outletID, deviceID, role)
		return err
	})
	return token, err
}
