package identity

import (
	"context"
	"net/http"
	"slices"
	"strings"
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
	Email          string    `json:"email,omitempty"`
	Name           string    `json:"name"`
	Disabled       bool      `json:"disabled"`
	HasPIN         bool      `json:"has_pin"`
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
		where user_id = $1 and business_id = $2 and disabled_at is null`, userID, businessID).Scan(&m.Role, &m.ScopeGroupIDs, &m.ScopeOutletIDs)
	if db.IsNoRows(err) {
		return access.Scope{}, access.ErrForbidden
	}
	if err != nil {
		return access.Scope{}, err
	}
	if m.Role == access.RoleCashier {
		return access.Scope{}, access.ErrPOSOnly
	}
	return s.scopeOf(ctx, userID, businessID, m)
}

// scopeOf resolves a membership's outlets.
func (s *Service) scopeOf(ctx context.Context, userID, businessID string, m Membership) (access.Scope, error) {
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

// Memberships lists the active businesses a user belongs to.
func (s *Service) Memberships(ctx context.Context, userID string) ([]Membership, error) {
	return s.listMembers(ctx, `where m.user_id = $1 and m.disabled_at is null`, userID)
}

// Members lists the people of a business. Owner and admin see everyone;
// managers see the cashiers of their outlets.
func (s *Service) Members(ctx context.Context) ([]Membership, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return nil, err
	}
	all, err := s.listMembers(ctx, `where m.business_id = $1`, sc.BusinessID)
	if err != nil || sc.IsAdmin() {
		return all, err
	}
	out := []Membership{}
	for _, m := range all {
		if m.Role == access.RoleCashier && anyAllowed(sc, m.ScopeOutletIDs) {
			out = append(out, m)
		}
	}
	return out, nil
}

func anyAllowed(sc access.Scope, outlets []string) bool {
	for _, o := range outlets {
		if sc.Allows(o) {
			return true
		}
	}
	return false
}

func allAllowed(sc access.Scope, outlets []string) bool {
	for _, o := range outlets {
		if !sc.Allows(o) {
			return false
		}
	}
	return len(outlets) > 0
}

func (s *Service) listMembers(ctx context.Context, where string, arg string) ([]Membership, error) {
	rows, err := s.pool.Query(ctx, `
		select m.id, m.user_id, coalesce(u.phone, ''), coalesce(u.email, ''), u.name, m.disabled_at is not null, u.pin_hash is not null,
		       m.business_id, m.role, m.scope_group_ids, m.scope_outlet_ids, m.created_at
		from identity.membership m join identity.user_account u on u.id = m.user_id `+where+` order by m.created_at`, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Membership, error) {
		var m Membership
		err := r.Scan(&m.ID, &m.UserID, &m.Phone, &m.Email, &m.Name, &m.Disabled, &m.HasPIN, &m.BusinessID, &m.Role, &m.ScopeGroupIDs, &m.ScopeOutletIDs, &m.CreatedAt)
		return m, err
	})
}

// NewMember adds a portal user to the business, by email (with a
// password the owner sets, for a new account) or by phone (OTP).
type NewMember struct {
	Name      string   `json:"name"`
	Email     string   `json:"email"`
	Password  string   `json:"password"`
	Phone     string   `json:"phone"`
	PIN       string   `json:"pin"` // POS PIN; with only a name it makes a POS-only account
	Role      string   `json:"role"`
	GroupIDs  []string `json:"group_ids"`
	OutletIDs []string `json:"outlet_ids"`
}

// AddMember adds a person to the business. The owner may add any role; an
// admin may add managers and cashiers; a manager may add cashiers for the
// outlets they manage.
func (s *Service) AddMember(ctx context.Context, scopes ScopeValidator, in NewMember) (Membership, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return Membership{}, err
	}
	if !access.ValidRole(in.Role) {
		return Membership{}, httpx.BadRequest("role must be owner, admin, area_manager, outlet_manager or cashier")
	}
	if in.Role == access.RoleCashier {
		if !allAllowed(sc, in.OutletIDs) {
			return Membership{}, httpx.BadRequest("a cashier needs outlet_ids you manage")
		}
	} else if !sc.IsAdmin() {
		return Membership{}, access.ErrForbidden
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
	case access.RoleOutletManager, access.RoleCashier:
		in.GroupIDs = nil
		if len(in.OutletIDs) == 0 {
			return Membership{}, httpx.BadRequest("an outlet manager or cashier needs outlet_ids")
		}
	}
	if err := scopes.ValidateScope(ctx, sc.BusinessID, in.GroupIDs, in.OutletIDs); err != nil {
		return Membership{}, err
	}
	m := Membership{ID: ids.New("mem"), BusinessID: sc.BusinessID, Role: in.Role,
		ScopeGroupIDs: nonNil(in.GroupIDs), ScopeOutletIDs: nonNil(in.OutletIDs)}
	var (
		phone, email     string
		salt, hash       []byte
		pinSalt, pinHash []byte
	)
	if in.PIN != "" {
		if err := checkPIN(in.PIN); err != nil {
			return Membership{}, err
		}
		if pinSalt, pinHash, err = hashPassword(in.PIN); err != nil {
			return Membership{}, err
		}
	}
	posOnly := in.Email == "" && in.Phone == ""
	if posOnly {
		// "Tambah kasir" in the app: a name and a PIN, no email. The
		// person can only use the POS on phones already set up.
		if in.Role != access.RoleCashier && in.Role != access.RoleOutletManager {
			return Membership{}, httpx.BadRequest("only cashiers and outlet managers can be added without an email")
		}
		if strings.TrimSpace(in.Name) == "" || pinHash == nil {
			return Membership{}, httpx.BadRequest("name and pin are required without an email")
		}
	} else if in.Email != "" {
		if email, err = NormalizeEmail(in.Email); err != nil {
			return Membership{}, err
		}
		if in.Password != "" {
			if err := checkPassword(in.Password); err != nil {
				return Membership{}, err
			}
			if salt, hash, err = hashPassword(in.Password); err != nil {
				return Membership{}, err
			}
		}
		m.Email = email
	} else {
		if phone, err = NormalizePhone(in.Phone); err != nil {
			return Membership{}, err
		}
		m.Phone = phone
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if posOnly {
			m.UserID, m.Name = ids.New("usr"), strings.TrimSpace(in.Name)
			_, err = tx.Exec(ctx, `insert into identity.user_account (id, name) values ($1, $2)`, m.UserID, m.Name)
		} else if email != "" {
			// Existing account: link it. New account: needs a password.
			err = tx.QueryRow(ctx, `select id from identity.user_account where lower(email) = $1`, email).Scan(&m.UserID)
			if db.IsNoRows(err) {
				if hash == nil {
					return httpx.BadRequest("password is required for a new account")
				}
				m.UserID = ids.New("usr")
				m.Name = strings.TrimSpace(in.Name)
				_, err = tx.Exec(ctx, `insert into identity.user_account (id, email, name, password_hash, password_salt) values ($1, $2, $3, $4, $5)`,
					m.UserID, email, m.Name, hash, salt)
			}
		} else {
			err = tx.QueryRow(ctx, `
				insert into identity.user_account (id, phone) values ($1, $2)
				on conflict (phone) do update set phone = excluded.phone
				returning id`, ids.New("usr"), phone).Scan(&m.UserID)
		}
		if err != nil {
			return err
		}
		if pinHash != nil {
			if _, err := tx.Exec(ctx, `update identity.user_account set pin_hash = $2, pin_salt = $3 where id = $1`, m.UserID, pinHash, pinSalt); err != nil {
				return err
			}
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

// MemberUpdate changes a person from the portal. Empty fields are kept.
type MemberUpdate struct {
	Name      string   `json:"name"`
	Password  string   `json:"password"`
	PIN       string   `json:"pin"` // reset the POS PIN
	Disabled  *bool    `json:"disabled"`
	OutletIDs []string `json:"outlet_ids"` // outlet managers and cashiers
}

// UpdateMember lets the owner or admin (or a manager, for cashiers of
// their outlets) rename, reset the password of, move or disable someone.
// Name and password are account-wide, so they can only be changed for
// accounts that belong to this business alone. Every change that removes
// access publishes AccessChanged, which ends the person's POS sessions.
func (s *Service) UpdateMember(ctx context.Context, scopes ScopeValidator, memberID string, in MemberUpdate) error {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return err
	}
	var m Membership
	err = s.pool.QueryRow(ctx, `select user_id, role, scope_outlet_ids from identity.membership where id = $1 and business_id = $2`,
		memberID, sc.BusinessID).Scan(&m.UserID, &m.Role, &m.ScopeOutletIDs)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	switch {
	case m.UserID == sc.UserID:
		return httpx.BadRequest("change your own account under Akun")
	case m.Role == access.RoleOwner && sc.Role != access.RoleOwner,
		m.Role == access.RoleAdmin && sc.Role != access.RoleOwner,
		!sc.IsAdmin() && (m.Role != access.RoleCashier || !allAllowed(sc, m.ScopeOutletIDs)):
		return access.ErrForbidden
	}
	if in.Name != "" || in.Password != "" || in.PIN != "" {
		var elsewhere int
		if err := s.pool.QueryRow(ctx, `select count(*) from identity.membership where user_id = $1 and business_id <> $2`,
			m.UserID, sc.BusinessID).Scan(&elsewhere); err != nil {
			return err
		}
		if elsewhere > 0 {
			return httpx.NewError(http.StatusForbidden, "shared_account", "this account is also used in another business; the person changes it themselves")
		}
	}
	var salt, hash []byte
	if in.Password != "" {
		if err := checkPassword(in.Password); err != nil {
			return err
		}
		if salt, hash, err = hashPassword(in.Password); err != nil {
			return err
		}
	}
	var pinSalt, pinHash []byte
	if in.PIN != "" {
		if err := checkPIN(in.PIN); err != nil {
			return err
		}
		if pinSalt, pinHash, err = hashPassword(in.PIN); err != nil {
			return err
		}
	}
	if in.OutletIDs != nil {
		if m.Role != access.RoleCashier && m.Role != access.RoleOutletManager {
			return httpx.BadRequest("only outlet managers and cashiers have outlet_ids")
		}
		if !allAllowed(sc, in.OutletIDs) {
			return access.ErrForbidden
		}
		if err := scopes.ValidateScope(ctx, sc.BusinessID, nil, in.OutletIDs); err != nil {
			return err
		}
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		lostAccess := false
		if n := strings.TrimSpace(in.Name); n != "" {
			if _, err := tx.Exec(ctx, `update identity.user_account set name = $2 where id = $1`, m.UserID, n); err != nil {
				return err
			}
		}
		if hash != nil {
			if _, err := tx.Exec(ctx, `update identity.user_account set password_hash = $2, password_salt = $3 where id = $1`, m.UserID, hash, salt); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update identity.session set revoked_at = now() where user_id = $1 and revoked_at is null`, m.UserID); err != nil {
				return err
			}
			lostAccess = true
		}
		if pinHash != nil {
			if _, err := tx.Exec(ctx, `update identity.user_account set pin_hash = $2, pin_salt = $3 where id = $1`, m.UserID, pinHash, pinSalt); err != nil {
				return err
			}
		}
		if in.OutletIDs != nil {
			if _, err := tx.Exec(ctx, `update identity.membership set scope_outlet_ids = $2 where id = $1`, memberID, in.OutletIDs); err != nil {
				return err
			}
			lostAccess = true
		}
		if in.Disabled != nil {
			q := `update identity.membership set disabled_at = null where id = $1`
			if *in.Disabled {
				q = `update identity.membership set disabled_at = coalesce(disabled_at, now()) where id = $1`
				lostAccess = true
			}
			if _, err := tx.Exec(ctx, q, memberID); err != nil {
				return err
			}
		}
		if lostAccess && s.onAccess != nil {
			return s.onAccess(ctx, tx, contracts.AccessChanged{UserID: m.UserID, BusinessID: sc.BusinessID})
		}
		return nil
	})
}

// POSGrant is where an account may work on the POS.
type POSGrant struct {
	BusinessID string
	Role       string
	OutletIDs  []string
}

// POSGrants lists, per active membership, the outlets the account may
// sell at. Every role may use the POS within its outlet scope.
func (s *Service) POSGrants(ctx context.Context, userID string) ([]POSGrant, error) {
	ms, err := s.listMembers(ctx, `where m.user_id = $1 and m.disabled_at is null`, userID)
	if err != nil {
		return nil, err
	}
	var out []POSGrant
	for _, m := range ms {
		sc, err := s.scopeOf(ctx, userID, m.BusinessID, m)
		if err != nil {
			return nil, err
		}
		outlets := sc.OutletIDs
		if sc.AllOutlets {
			if outlets, err = s.outlets.AllOutlets(ctx, m.BusinessID); err != nil {
				return nil, err
			}
		}
		if len(outlets) > 0 {
			out = append(out, POSGrant{BusinessID: m.BusinessID, Role: m.Role, OutletIDs: outlets})
		}
	}
	return out, nil
}
