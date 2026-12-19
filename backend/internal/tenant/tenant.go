// Package tenant owns businesses, outlet groups and outlets (branches).
package tenant

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

type Business struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	TimeZone          string    `json:"time_zone"`
	BusinessDayCutoff string    `json:"business_day_cutoff"`
	CreatedAt         time.Time `json:"created_at"`
}

type Group struct {
	ID         string    `json:"id"`
	BusinessID string    `json:"business_id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"created_at"`
}

type Outlet struct {
	ID                string     `json:"id"`
	BusinessID        string     `json:"business_id"`
	GroupID           string     `json:"group_id,omitempty"`
	Name              string     `json:"name"`
	TimeZone          string     `json:"time_zone"`
	BusinessDayCutoff string     `json:"business_day_cutoff"`
	SettlementMode    string     `json:"settlement_mode"`
	Address           string     `json:"address"`
	NPWPD             string     `json:"npwpd"`
	ServiceRateBP     int        `json:"service_rate_bp"`
	PB1RateBP         int        `json:"pb1_rate_bp"`
	Plan              string     `json:"plan"`
	ProTrialUntil     *time.Time `json:"pro_trial_until,omitempty"`
	// Pro is true on the Pro plan or during the trial.
	Pro       bool      `json:"pro"`
	CreatedAt time.Time `json:"created_at"`
}

// Indonesian time zones only: WIB, WITA, WIT.
var timeZones = map[string]bool{"Asia/Jakarta": true, "Asia/Makassar": true, "Asia/Jayapura": true}

var cutoffRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

var errConflict = httpx.NewError(http.StatusConflict, "conflict", "a record with this name already exists")

type Service struct {
	pool      *pgxpool.Pool
	onCreated contracts.BusinessCreatedHandler
}

func NewService(pool *pgxpool.Pool, onCreated contracts.BusinessCreatedHandler) *Service {
	return &Service{pool: pool, onCreated: onCreated}
}

type NewBusiness struct {
	Name              string `json:"name"`
	TimeZone          string `json:"time_zone"`
	BusinessDayCutoff string `json:"business_day_cutoff"`
}

// CreateBusiness creates a business. When ownerUserID is set, it publishes
// BusinessCreated in the same transaction so the creator becomes owner.
func (s *Service) CreateBusiness(ctx context.Context, in NewBusiness, ownerUserID string) (Business, error) {
	if in.Name == "" {
		return Business{}, httpx.BadRequest("name is required")
	}
	tz, cutoff, err := zoneAndCutoff(in.TimeZone, in.BusinessDayCutoff)
	if err != nil {
		return Business{}, err
	}
	b := Business{ID: ids.New("biz"), Name: in.Name, TimeZone: tz, BusinessDayCutoff: cutoff}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			insert into tenant.business (id, name, time_zone, business_day_cutoff)
			values ($1, $2, $3, $4::time) returning created_at`,
			b.ID, b.Name, b.TimeZone, b.BusinessDayCutoff).Scan(&b.CreatedAt)
		if err != nil || ownerUserID == "" || s.onCreated == nil {
			return err
		}
		return s.onCreated(ctx, tx, contracts.BusinessCreated{BusinessID: b.ID, OwnerUserID: ownerUserID})
	})
	return b, err
}

func (s *Service) GetBusiness(ctx context.Context, id string) (Business, error) {
	var b Business
	err := s.pool.QueryRow(ctx, `
		select id, name, time_zone, to_char(business_day_cutoff, 'HH24:MI'), created_at
		from tenant.business where id = $1`, id).Scan(&b.ID, &b.Name, &b.TimeZone, &b.BusinessDayCutoff, &b.CreatedAt)
	if db.IsNoRows(err) {
		return b, httpx.ErrNotFound
	}
	return b, err
}

type NewOutlet struct {
	Name              string `json:"name"`
	GroupID           string `json:"group_id"`
	TimeZone          string `json:"time_zone"`
	BusinessDayCutoff string `json:"business_day_cutoff"`
	SettlementMode    string `json:"settlement_mode"`
}

func (s *Service) CreateOutlet(ctx context.Context, businessID string, in NewOutlet) (Outlet, error) {
	if in.Name == "" {
		return Outlet{}, httpx.BadRequest("name is required")
	}
	tz, cutoff, err := zoneAndCutoff(in.TimeZone, in.BusinessDayCutoff)
	if err != nil {
		return Outlet{}, err
	}
	mode := in.SettlementMode
	if mode == "" {
		mode = "central"
	}
	if mode != "central" && mode != "own_account" {
		return Outlet{}, httpx.BadRequest("settlement_mode must be central or own_account")
	}
	if _, err := s.GetBusiness(ctx, businessID); err != nil {
		return Outlet{}, err
	}
	if in.GroupID != "" {
		if err := s.ValidateScope(ctx, businessID, []string{in.GroupID}, nil); err != nil {
			return Outlet{}, err
		}
	}
	o := Outlet{ID: ids.New("out"), BusinessID: businessID, GroupID: in.GroupID, Name: in.Name,
		TimeZone: tz, BusinessDayCutoff: cutoff, SettlementMode: mode}
	err = s.pool.QueryRow(ctx, `
		insert into tenant.outlet (id, business_id, group_id, name, time_zone, business_day_cutoff, settlement_mode)
		values ($1, $2, nullif($3, ''), $4, $5, $6::time, $7) returning created_at`,
		o.ID, o.BusinessID, o.GroupID, o.Name, o.TimeZone, o.BusinessDayCutoff, o.SettlementMode).Scan(&o.CreatedAt)
	return o, err
}

const outletCols = `id, business_id, coalesce(group_id, ''), name, time_zone, to_char(business_day_cutoff, 'HH24:MI'), settlement_mode,
	address, npwpd, service_rate_bp, pb1_rate_bp, plan, pro_trial_until, created_at`

func scanOutlet(r pgx.Row) (Outlet, error) {
	var o Outlet
	err := r.Scan(&o.ID, &o.BusinessID, &o.GroupID, &o.Name, &o.TimeZone, &o.BusinessDayCutoff, &o.SettlementMode,
		&o.Address, &o.NPWPD, &o.ServiceRateBP, &o.PB1RateBP, &o.Plan, &o.ProTrialUntil, &o.CreatedAt)
	o.Pro = o.Plan == "pro" || (o.ProTrialUntil != nil && time.Now().Before(*o.ProTrialUntil))
	return o, err
}

// OutletUpdate changes an outlet's details. Nil fields are kept.
type OutletUpdate struct {
	Name              *string `json:"name"`
	Address           *string `json:"address"`
	NPWPD             *string `json:"npwpd"`
	ServiceRateBP     *int    `json:"service_rate_bp"`
	PB1RateBP         *int    `json:"pb1_rate_bp"`
	BusinessDayCutoff *string `json:"business_day_cutoff"`
}

// UpdateOutlet changes receipt, tax and business-day settings.
func (s *Service) UpdateOutlet(ctx context.Context, businessID, id string, in OutletUpdate) (Outlet, error) {
	o, err := s.GetOutlet(ctx, id)
	if err != nil || o.BusinessID != businessID {
		return Outlet{}, httpx.ErrNotFound
	}
	if in.Name != nil && *in.Name == "" {
		return Outlet{}, httpx.BadRequest("name is required")
	}
	if in.ServiceRateBP != nil && (*in.ServiceRateBP < 0 || *in.ServiceRateBP > 2000) {
		return Outlet{}, httpx.BadRequest("service_rate_bp must be 0 to 2000")
	}
	if in.PB1RateBP != nil && (*in.PB1RateBP < 0 || *in.PB1RateBP > 1000) {
		return Outlet{}, httpx.BadRequest("pb1_rate_bp must be 0 to 1000")
	}
	if in.BusinessDayCutoff != nil && !cutoffRe.MatchString(*in.BusinessDayCutoff) {
		return Outlet{}, httpx.BadRequest("business_day_cutoff must be HH:MM")
	}
	_, err = s.pool.Exec(ctx, `
		update tenant.outlet set
			name = coalesce($2, name), address = coalesce($3, address), npwpd = coalesce($4, npwpd),
			service_rate_bp = coalesce($5, service_rate_bp), pb1_rate_bp = coalesce($6, pb1_rate_bp),
			business_day_cutoff = coalesce($7::time, business_day_cutoff)
		where id = $1`, id, in.Name, in.Address, in.NPWPD, in.ServiceRateBP, in.PB1RateBP, in.BusinessDayCutoff)
	if err != nil {
		return Outlet{}, err
	}
	return s.GetOutlet(ctx, id)
}

// ProTrialDays is the free Pro trial per outlet.
const ProTrialDays = 30

// StartProTrial gives an outlet 30 days of Pro, once.
func (s *Service) StartProTrial(ctx context.Context, businessID, id string) (Outlet, error) {
	tag, err := s.pool.Exec(ctx, `update tenant.outlet set pro_trial_until = now() + make_interval(days => $3)
		where id = $1 and business_id = $2 and plan = 'basic' and pro_trial_until is null`, id, businessID, ProTrialDays)
	if err != nil {
		return Outlet{}, err
	}
	if tag.RowsAffected() == 0 {
		o, err := s.GetOutlet(ctx, id)
		if err != nil || o.BusinessID != businessID {
			return Outlet{}, httpx.ErrNotFound
		}
		return Outlet{}, httpx.NewError(http.StatusConflict, "trial_used", "this outlet already used its Pro trial or is on Pro")
	}
	return s.GetOutlet(ctx, id)
}

// SetPlan is used by our team (billing comes later).
func (s *Service) SetPlan(ctx context.Context, id, plan string) error {
	if plan != "basic" && plan != "pro" {
		return httpx.BadRequest("plan must be basic or pro")
	}
	tag, err := s.pool.Exec(ctx, `update tenant.outlet set plan = $2 where id = $1`, id, plan)
	if err == nil && tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return err
}

// GetOutlet is used by other modules through their own small interfaces.
func (s *Service) GetOutlet(ctx context.Context, id string) (Outlet, error) {
	o, err := scanOutlet(s.pool.QueryRow(ctx, `select `+outletCols+` from tenant.outlet where id = $1`, id))
	if db.IsNoRows(err) {
		return o, httpx.ErrNotFound
	}
	return o, err
}

// DayClock returns the time zone and business-day cut-off of an outlet, or
// of the business when outletID is empty.
func (s *Service) DayClock(ctx context.Context, businessID, outletID string) (string, string, error) {
	var tz, cutoff string
	var err error
	if outletID != "" {
		err = s.pool.QueryRow(ctx, `select time_zone, to_char(business_day_cutoff, 'HH24:MI') from tenant.outlet where id = $1 and business_id = $2`,
			outletID, businessID).Scan(&tz, &cutoff)
	} else {
		err = s.pool.QueryRow(ctx, `select time_zone, to_char(business_day_cutoff, 'HH24:MI') from tenant.business where id = $1`,
			businessID).Scan(&tz, &cutoff)
	}
	if db.IsNoRows(err) {
		return "", "", httpx.ErrNotFound
	}
	return tz, cutoff, err
}

// ListOutlets returns a business's outlets. only == nil means all.
func (s *Service) ListOutlets(ctx context.Context, businessID string, only []string) ([]Outlet, error) {
	rows, err := s.pool.Query(ctx, `select `+outletCols+` from tenant.outlet
		where business_id = $1 and ($2::text[] is null or id = any($2)) order by name`, businessID, only)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Outlet, error) { return scanOutlet(r) })
}

// SetOutletGroup moves an outlet into a group ("" removes it).
func (s *Service) SetOutletGroup(ctx context.Context, businessID, outletID, groupID string) error {
	if groupID != "" {
		if err := s.ValidateScope(ctx, businessID, []string{groupID}, nil); err != nil {
			return err
		}
	}
	tag, err := s.pool.Exec(ctx, `update tenant.outlet set group_id = nullif($3, '') where id = $2 and business_id = $1`,
		businessID, outletID, groupID)
	if err == nil && tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return err
}

func (s *Service) CreateGroup(ctx context.Context, businessID, name string) (Group, error) {
	if name == "" {
		return Group{}, httpx.BadRequest("name is required")
	}
	g := Group{ID: ids.New("grp"), BusinessID: businessID, Name: name}
	err := s.pool.QueryRow(ctx, `insert into tenant.outlet_group (id, business_id, name) values ($1, $2, $3) returning created_at`,
		g.ID, g.BusinessID, g.Name).Scan(&g.CreatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Group{}, errConflict
	}
	return g, err
}

func (s *Service) ListGroups(ctx context.Context, businessID string) ([]Group, error) {
	rows, err := s.pool.Query(ctx, `select id, business_id, name, created_at from tenant.outlet_group where business_id = $1 order by name`, businessID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Group])
}

// OutletsInGroups returns outlet IDs of the business in the given groups.
func (s *Service) OutletsInGroups(ctx context.Context, businessID string, groupIDs []string) ([]string, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `select id from tenant.outlet where business_id = $1 and group_id = any($2)`, businessID, groupIDs)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// ValidateScope checks that groups and outlets belong to the business.
func (s *Service) ValidateScope(ctx context.Context, businessID string, groupIDs, outletIDs []string) error {
	check := func(table string, idsIn []string) error {
		if len(idsIn) == 0 {
			return nil
		}
		var n int
		if err := s.pool.QueryRow(ctx, `select count(distinct id) from tenant.`+table+` where business_id = $1 and id = any($2)`,
			businessID, idsIn).Scan(&n); err != nil {
			return err
		}
		if n != len(uniq(idsIn)) {
			return httpx.BadRequest(fmt.Sprintf("unknown %s for this business", table))
		}
		return nil
	}
	if err := check("outlet_group", groupIDs); err != nil {
		return err
	}
	return check("outlet", outletIDs)
}

func uniq(in []string) map[string]bool {
	m := map[string]bool{}
	for _, v := range in {
		m[v] = true
	}
	return m
}

func zoneAndCutoff(tz, cutoff string) (string, string, error) {
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	if !timeZones[tz] {
		return "", "", httpx.BadRequest("time_zone must be Asia/Jakarta, Asia/Makassar or Asia/Jayapura")
	}
	if cutoff == "" {
		cutoff = "00:00"
	}
	if !cutoffRe.MatchString(cutoff) {
		return "", "", httpx.BadRequest(fmt.Sprintf("business_day_cutoff %q must be HH:MM", cutoff))
	}
	return tz, cutoff, nil
}

// AllOutlets returns every outlet ID of the business.
func (s *Service) AllOutlets(ctx context.Context, businessID string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `select id from tenant.outlet where business_id = $1 order by name`, businessID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
