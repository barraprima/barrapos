// Package access holds the caller's identity and outlet scope for portal
// requests (SYSTEM_DESIGN §8.3). Modules read the scope from the context
// and filter every outlet query with it.
package access

import (
	"context"
	"net/http"
	"slices"

	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

const (
	RoleOwner         = "owner"
	RoleAdmin         = "admin"
	RoleAreaManager   = "area_manager"
	RoleOutletManager = "outlet_manager"
	// RoleCashier works on the POS only and never reaches the portal.
	RoleCashier = "cashier"
)

// ValidRole reports whether r is a known role.
func ValidRole(r string) bool {
	return r == RoleOwner || r == RoleAdmin || r == RoleAreaManager || r == RoleOutletManager || r == RoleCashier
}

// ErrPOSOnly is returned when a cashier account calls the portal.
var ErrPOSOnly = httpx.NewError(http.StatusForbidden, "pos_only", "cashier accounts can only use the BarraPOS app")

// User is the signed-in portal user.
type User struct {
	ID    string
	Phone string
	Email string
	Name  string
}

// Scope is what the user may see and do inside one business.
type Scope struct {
	UserID     string
	BusinessID string
	Role       string
	AllOutlets bool     // owner and admin
	OutletIDs  []string // resolved outlets for area and outlet managers
}

// Allows reports whether the scope covers an outlet.
func (s Scope) Allows(outletID string) bool {
	return s.AllOutlets || slices.Contains(s.OutletIDs, outletID)
}

// IsAdmin is true for owner and admin.
func (s Scope) IsAdmin() bool { return s.Role == RoleOwner || s.Role == RoleAdmin }

// OutletFilter returns the outlet IDs to filter by, or nil for "all".
func (s Scope) OutletFilter() []string {
	if s.AllOutlets {
		return nil
	}
	if s.OutletIDs == nil {
		return []string{}
	}
	return s.OutletIDs
}

type userKey struct{}
type scopeKey struct{}

func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey{}).(User)
	return u, ok
}

func WithScope(ctx context.Context, s Scope) context.Context {
	return context.WithValue(ctx, scopeKey{}, s)
}

func ScopeFrom(ctx context.Context) (Scope, bool) {
	s, ok := ctx.Value(scopeKey{}).(Scope)
	return s, ok
}

// ErrForbidden is returned when the scope does not cover the action.
var ErrForbidden = httpx.NewError(http.StatusForbidden, "forbidden", "not allowed for your role or outlets")

// MustScope returns the scope or ErrForbidden.
func MustScope(ctx context.Context) (Scope, error) {
	s, ok := ScopeFrom(ctx)
	if !ok {
		return Scope{}, ErrForbidden
	}
	return s, nil
}

// RequireAdmin allows owner and admin only.
func RequireAdmin(ctx context.Context) (Scope, error) {
	s, err := MustScope(ctx)
	if err != nil || !s.IsAdmin() {
		return Scope{}, ErrForbidden
	}
	return s, nil
}

// RequireOutlet allows a caller whose scope covers the outlet.
func RequireOutlet(ctx context.Context, outletID string) (Scope, error) {
	s, err := MustScope(ctx)
	if err != nil || !s.Allows(outletID) {
		return Scope{}, ErrForbidden
	}
	return s, nil
}

// Device is the authenticated outlet device of an app request.
type Device struct {
	ID         string
	BusinessID string
	OutletID   string
	Mode       string
}

// Cashier is the staff member signed in with a PIN on the device.
type Cashier struct {
	SessionID string
	MemberID  string
	UserID    string // the account behind the POS profile
	Name      string
	Role      string // role at sign-in
}

// Manages reports whether the signed-in person is an owner or manager
// (Ringkasan in the app).
func (c Cashier) Manages() bool { return c.Role != "" && c.Role != RoleCashier }

type deviceKey struct{}
type cashierKey struct{}

func WithDevice(ctx context.Context, d Device) context.Context {
	return context.WithValue(ctx, deviceKey{}, d)
}

func DeviceFrom(ctx context.Context) (Device, bool) {
	d, ok := ctx.Value(deviceKey{}).(Device)
	return d, ok
}

func WithCashier(ctx context.Context, c Cashier) context.Context {
	return context.WithValue(ctx, cashierKey{}, c)
}

func CashierFrom(ctx context.Context) (Cashier, bool) {
	c, ok := ctx.Value(cashierKey{}).(Cashier)
	return c, ok
}

// ErrNoCashier means the app must sign a cashier in with a PIN first.
var ErrNoCashier = httpx.NewError(http.StatusUnauthorized, "cashier_required", "sign in with a cashier PIN first")
