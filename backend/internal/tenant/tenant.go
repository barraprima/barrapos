// Package tenant owns businesses and their outlets (branches).
package tenant

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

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

type Outlet struct {
	ID                string    `json:"id"`
	BusinessID        string    `json:"business_id"`
	Name              string    `json:"name"`
	TimeZone          string    `json:"time_zone"`
	BusinessDayCutoff string    `json:"business_day_cutoff"`
	SettlementMode    string    `json:"settlement_mode"`
	CreatedAt         time.Time `json:"created_at"`
}

// Indonesian time zones only: WIB, WITA, WIT.
var timeZones = map[string]bool{"Asia/Jakarta": true, "Asia/Makassar": true, "Asia/Jayapura": true}

var cutoffRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type NewBusiness struct {
	Name              string `json:"name"`
	TimeZone          string `json:"time_zone"`
	BusinessDayCutoff string `json:"business_day_cutoff"`
}

func (s *Service) CreateBusiness(ctx context.Context, in NewBusiness) (Business, error) {
	if in.Name == "" {
		return Business{}, httpx.BadRequest("name is required")
	}
	tz, cutoff, err := zoneAndCutoff(in.TimeZone, in.BusinessDayCutoff)
	if err != nil {
		return Business{}, err
	}
	b := Business{ID: ids.New("biz"), Name: in.Name, TimeZone: tz, BusinessDayCutoff: cutoff}
	err = s.pool.QueryRow(ctx, `
		insert into tenant.business (id, name, time_zone, business_day_cutoff)
		values ($1, $2, $3, $4::time) returning created_at`,
		b.ID, b.Name, b.TimeZone, b.BusinessDayCutoff).Scan(&b.CreatedAt)
	return b, err
}

type NewOutlet struct {
	Name              string `json:"name"`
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
	var exists bool
	if err := s.pool.QueryRow(ctx, `select exists(select 1 from tenant.business where id = $1)`, businessID).Scan(&exists); err != nil {
		return Outlet{}, err
	}
	if !exists {
		return Outlet{}, httpx.ErrNotFound
	}
	o := Outlet{ID: ids.New("out"), BusinessID: businessID, Name: in.Name, TimeZone: tz, BusinessDayCutoff: cutoff, SettlementMode: mode}
	err = s.pool.QueryRow(ctx, `
		insert into tenant.outlet (id, business_id, name, time_zone, business_day_cutoff, settlement_mode)
		values ($1, $2, $3, $4, $5::time, $6) returning created_at`,
		o.ID, o.BusinessID, o.Name, o.TimeZone, o.BusinessDayCutoff, o.SettlementMode).Scan(&o.CreatedAt)
	return o, err
}

// GetOutlet is used by other modules through their own small interfaces.
func (s *Service) GetOutlet(ctx context.Context, id string) (Outlet, error) {
	var o Outlet
	err := s.pool.QueryRow(ctx, `
		select id, business_id, name, time_zone, to_char(business_day_cutoff, 'HH24:MI'), settlement_mode, created_at
		from tenant.outlet where id = $1`, id).
		Scan(&o.ID, &o.BusinessID, &o.Name, &o.TimeZone, &o.BusinessDayCutoff, &o.SettlementMode, &o.CreatedAt)
	if db.IsNoRows(err) {
		return o, httpx.ErrNotFound
	}
	return o, err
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
		return "", "", httpx.NewError(http.StatusBadRequest, "bad_request", fmt.Sprintf("business_day_cutoff %q must be HH:MM", cutoff))
	}
	return tz, cutoff, nil
}
