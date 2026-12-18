package identity

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// ScopeValidator is implemented by the tenant module.
type ScopeValidator interface {
	ValidateScope(ctx context.Context, businessID string, groupIDs, outletIDs []string) error
}

type Membership struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	Phone          string    `json:"phone,omitempty"`
	BusinessID     string    `json:"business_id"`
	Role           string    `json:"role"`
	ScopeGroupIDs  []string  `json:"scope_group_ids"`
	ScopeOutletIDs []string  `json:"scope_outlet_ids"`
	CreatedAt      time.Time `json:"created_at"`
}

// OnBusinessCreated makes the creator the owner, inside the tenant
// module's transaction.
func (s *Service) OnBusinessCreated(ctx context.Context, tx pgx.Tx, e contracts.BusinessCreated) error {
	_, err := tx.Exec(ctx, `insert into identity.membership (id, user_id, business_id, role) values ($1, $2, $3, 'owner')`,
		ids.New("mem"), e.OwnerUserID, e.BusinessID)
	return err
}

// ResolveScope turns a membership into the outlets the user may see.
func (s *Service) ResolveScope(ctx context.Context, userID, businessID string) (access.Scope, error) {
	var m Membership
	err := s.pool.QueryRow(ctx, `
		select role, scope_group_ids, scope_outlet_ids from identity.membership
		where user_id = $1 and business_id = $2`, userID, businessID).Scan(&m.Role, &m.ScopeGroupIDs, &m.ScopeOutletIDs)
	if db.IsNoRows(err) {
		return access.Scope{}, access.ErrForbidden
	}
	if err != nil {
		return access.Scope{}, err
	}
	sc := access.Scope{UserID: userID, BusinessID: businessID, Role: m.Role}
	switch m.Role {
	case access.RoleOwner, access.RoleAdmin:
		sc.AllOutlets = true
	case access.RoleAreaManager:
		inGroups, err := s.outlets.OutletsInGroups(ctx, businessID, m.ScopeGroupIDs)
		if err != nil {
			return access.Scope{}, err
		}
		sc.OutletIDs = slices.Compact(slices.Sorted(slices.Values(append(inGroups, m.ScopeOutletIDs...))))
	default:
		sc.OutletIDs = m.ScopeOutletIDs
	}
	return sc, nil
}

// Memberships lists the businesses a user belongs to.
func (s *Service) Memberships(ctx context.Context, userID string) ([]Membership, error) {
	return s.listMembers(ctx, `where m.user_id = $1`, userID)
}

// Members lists the people of a business (owner and admin only).
func (s *Service) Members(ctx context.Context) ([]Membership, error) {
	sc, err := access.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	return s.listMembers(ctx, `where m.business_id = $1`, sc.BusinessID)
}

func (s *Service) listMembers(ctx context.Context, where string, arg string) ([]Membership, error) {
	rows, err := s.pool.Query(ctx, `
		select m.id, m.user_id, u.phone, m.business_id, m.role, m.scope_group_ids, m.scope_outlet_ids, m.created_at
		from identity.membership m join identity.user_account u on u.id = m.user_id `+where+` order by m.created_at`, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Membership, error) {
		var m Membership
		err := r.Scan(&m.ID, &m.UserID, &m.Phone, &m.BusinessID, &m.Role, &m.ScopeGroupIDs, &m.ScopeOutletIDs, &m.CreatedAt)
		return m, err
	})
}

type NewMember struct {
	Phone     string   `json:"phone"`
	Role      string   `json:"role"`
	GroupIDs  []string `json:"group_ids"`
	OutletIDs []string `json:"outlet_ids"`
}

// AddMember invites someone by phone. The owner may add any role; an
// admin may add area and outlet managers. The person signs in with OTP.
func (s *Service) AddMember(ctx context.Context, scopes ScopeValidator, in NewMember) (Membership, error) {
	sc, err := access.RequireAdmin(ctx)
	if err != nil {
		return Membership{}, err
	}
	if !access.ValidRole(in.Role) {
		return Membership{}, httpx.BadRequest("role must be owner, admin, area_manager or outlet_manager")
	}
	if (in.Role == access.RoleOwner || in.Role == access.RoleAdmin) && sc.Role != access.RoleOwner {
		return Membership{}, access.ErrForbidden
	}
	switch in.Role {
	case access.RoleOwner, access.RoleAdmin:
		in.GroupIDs, in.OutletIDs = nil, nil
	case access.RoleAreaManager:
		if len(in.GroupIDs) == 0 {
			return Membership{}, httpx.BadRequest("an area manager needs group_ids")
		}
	case access.RoleOutletManager:
		in.GroupIDs = nil
		if len(in.OutletIDs) == 0 {
			return Membership{}, httpx.BadRequest("an outlet manager needs outlet_ids")
		}
	}
	if err := scopes.ValidateScope(ctx, sc.BusinessID, in.GroupIDs, in.OutletIDs); err != nil {
		return Membership{}, err
	}
	phone, err := NormalizePhone(in.Phone)
	if err != nil {
		return Membership{}, err
	}
	m := Membership{ID: ids.New("mem"), Phone: phone, BusinessID: sc.BusinessID, Role: in.Role,
		ScopeGroupIDs: nonNil(in.GroupIDs), ScopeOutletIDs: nonNil(in.OutletIDs)}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			insert into identity.user_account (id, phone) values ($1, $2)
			on conflict (phone) do update set phone = excluded.phone
			returning id`, ids.New("usr"), phone).Scan(&m.UserID)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `
			insert into identity.membership (id, user_id, business_id, role, scope_group_ids, scope_outlet_ids)
			values ($1, $2, $3, $4, $5, $6)
			on conflict (user_id, business_id) do nothing
			returning created_at`, m.ID, m.UserID, m.BusinessID, m.Role, m.ScopeGroupIDs, m.ScopeOutletIDs).Scan(&m.CreatedAt)
		if db.IsNoRows(err) {
			return httpx.NewError(409, "conflict", "this person is already a member")
		}
		return err
	})
	return m, err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
