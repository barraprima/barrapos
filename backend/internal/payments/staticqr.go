package payments

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// Outlet is what this module needs to know about an outlet.
type Outlet struct {
	ID             string
	BusinessID     string
	SettlementMode string
}

// OutletLookup is implemented by the tenant module.
type OutletLookup interface {
	LookupPaymentOutlet(ctx context.Context, id string) (Outlet, error)
}

type StaticQR struct {
	ID                string    `json:"id"`
	BusinessID        string    `json:"business_id"`
	Provider          string    `json:"provider"`
	ProviderQRRef     string    `json:"provider_qr_ref"`
	Scope             string    `json:"scope"`
	OutletID          string    `json:"outlet_id,omitempty"`
	AnnounceOutletIDs []string  `json:"announce_outlet_ids"`
	CreatedAt         time.Time `json:"created_at"`
}

type StaticQRs struct {
	pool    *pgxpool.Pool
	outlets OutletLookup
}

func NewStaticQRs(pool *pgxpool.Pool, outlets OutletLookup) *StaticQRs {
	return &StaticQRs{pool: pool, outlets: outlets}
}

type NewStaticQR struct {
	Provider          string   `json:"provider"`
	ProviderQRRef     string   `json:"provider_qr_ref"`
	Scope             string   `json:"scope"`
	OutletID          string   `json:"outlet_id"`
	AnnounceOutletIDs []string `json:"announce_outlet_ids"`
}

// Create registers a static QR. Rules (PRD FR-26):
//   - scope outlet: one outlet, announced there only.
//   - scope business: no outlet; announced on the listed outlets, which
//     must be central-settlement outlets of the same business.
func (s *StaticQRs) Create(ctx context.Context, businessID string, in NewStaticQR) (StaticQR, error) {
	if in.Provider == "" || in.ProviderQRRef == "" {
		return StaticQR{}, httpx.BadRequest("provider and provider_qr_ref are required")
	}
	q := StaticQR{ID: ids.New("sqr"), BusinessID: businessID, Provider: in.Provider, ProviderQRRef: in.ProviderQRRef, Scope: in.Scope}
	switch in.Scope {
	case "outlet":
		o, err := s.outlets.LookupPaymentOutlet(ctx, in.OutletID)
		if err != nil || o.BusinessID != businessID {
			return StaticQR{}, httpx.BadRequest("outlet_id must be an outlet of this business")
		}
		q.OutletID = o.ID
		q.AnnounceOutletIDs = []string{o.ID}
	case "business":
		if in.OutletID != "" {
			return StaticQR{}, httpx.BadRequest("a business-scope QR has no outlet_id")
		}
		if len(in.AnnounceOutletIDs) == 0 {
			return StaticQR{}, httpx.BadRequest("announce_outlet_ids is required for a business-scope QR")
		}
		for _, id := range in.AnnounceOutletIDs {
			o, err := s.outlets.LookupPaymentOutlet(ctx, id)
			if err != nil || o.BusinessID != businessID {
				return StaticQR{}, httpx.BadRequest("announce outlet " + id + " is not an outlet of this business")
			}
			if o.SettlementMode != "central" {
				return StaticQR{}, httpx.BadRequest("own-account outlet " + id + " cannot use a business-scope QR")
			}
		}
		q.AnnounceOutletIDs = slices.Compact(slices.Sorted(slices.Values(in.AnnounceOutletIDs)))
	default:
		return StaticQR{}, httpx.BadRequest("scope must be outlet or business")
	}

	err := s.pool.QueryRow(ctx, `
		insert into payments.static_qr (id, business_id, provider, provider_qr_ref, scope, outlet_id, announce_outlet_ids)
		values ($1, $2, $3, $4, $5, nullif($6, ''), $7) returning created_at`,
		q.ID, q.BusinessID, q.Provider, q.ProviderQRRef, q.Scope, q.OutletID, q.AnnounceOutletIDs).Scan(&q.CreatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return StaticQR{}, httpx.NewError(http.StatusConflict, "conflict", "this provider QR reference is already registered")
	}
	return q, err
}

// RegisterBusiness adds portal routes (owner and admin only).
func (s *StaticQRs) RegisterBusiness(g *echo.Group) {
	g.POST("/static-qrs", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.RequireAdmin(ctx)
		if err != nil {
			return err
		}
		var in NewStaticQR
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		q, err := s.Create(ctx, sc.BusinessID, in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, q)
	})
}

func (s *StaticQRs) RegisterOps(g *echo.Group) {
	g.POST("/businesses/:business_id/static-qrs", func(c echo.Context) error {
		var in NewStaticQR
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		q, err := s.Create(c.Request().Context(), c.Param("business_id"), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, q)
	})
}
