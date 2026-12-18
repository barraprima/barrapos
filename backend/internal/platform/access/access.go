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
)

// ValidRole reports whether r is a portal role.
func ValidRole(r string) bool {
	return r == RoleOwner || r == RoleAdmin || r == RoleAreaManager || r == RoleOutletManager
}

// User is the signed-in portal user.
type User struct {
	ID    string
	Phone string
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
