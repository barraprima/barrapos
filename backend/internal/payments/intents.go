package payments

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/riverqueue/river"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/queue"
)

// DefaultIntentTTL is how long a dynamic QR stays payable (PRD FR-8).
const DefaultIntentTTL = 5 * time.Minute

// ShiftLookup is implemented by the staff module.
type ShiftLookup interface {
	OpenShiftID(ctx context.Context, deviceID string) (string, error)
}

type Intent struct {
	ID        string     `json:"id"`
	OutletID  string     `json:"outlet_id"`
	Amount    int64      `json:"amount"`
	Note      string     `json:"note,omitempty"`
	QRString  string     `json:"qr_string"`
	Status    string     `json:"status"`
	ExpiresAt time.Time  `json:"expires_at"`
	PaidAt    *time.Time `json:"paid_at,omitempty"`
	PaymentID string     `json:"payment_id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type Intents struct {
	pool      *pgxpool.Pool
	providers Registry
	provider  string // aggregator used for new intents (per business later)
	shifts    ShiftLookup
	ttl       time.Duration
}

func NewIntents(pool *pgxpool.Pool, providers Registry, provider string, shifts ShiftLookup, ttl time.Duration) *Intents {
	if ttl <= 0 {
		ttl = DefaultIntentTTL
	}
	return &Intents{pool: pool, providers: providers, provider: provider, shifts: shifts, ttl: ttl}
}

type NewIntent struct {
	Amount          int64  `json:"amount"`
	Note            string `json:"note"`
	ClientRequestID string `json:"client_request_id"`
}

var errNoDynamic = httpx.NewError(http.StatusServiceUnavailable, "dynamic_qris_unavailable", "dynamic QRIS is not available; use static QRIS or cash")

// Create asks the aggregator for a dynamic QR for the amount. It is
// idempotent on (device, client_request_id): a retry after a timeout
// returns the same QR instead of a second one.
func (s *Intents) Create(ctx context.Context, in NewIntent) (Intent, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Intent{}, httpx.ErrUnauthorized
	}
	cashier, ok := access.CashierFrom(ctx)
	if !ok {
		return Intent{}, access.ErrNoCashier
	}
	if in.Amount < 1000 || in.Amount > 10_000_000 {
		return Intent{}, httpx.BadRequest("amount must be between 1.000 and 10.000.000")
	}
	if in.ClientRequestID == "" || len(in.ClientRequestID) > 64 || len(in.Note) > 140 {
		return Intent{}, httpx.BadRequest("client_request_id is required; note max 140 characters")
	}
	if existing, err := s.byClientRequest(ctx, dev.ID, in.ClientRequestID); err == nil {
		return existing, nil
	}
	shiftID, err := s.shifts.OpenShiftID(ctx, dev.ID)
	if err != nil {
		return Intent{}, err
	}
	p, ok := s.providers[s.provider].(DynamicQRProvider)
	if !ok {
		return Intent{}, errNoDynamic
	}
	it := Intent{ID: ids.New("pin"), OutletID: dev.OutletID, Amount: in.Amount, Note: in.Note, Status: "pending",
		ExpiresAt: time.Now().Add(s.ttl).UTC()}
	qr, err := p.CreateDynamicQR(ctx, DynamicQRRequest{ExternalID: it.ID, Amount: it.Amount, ExpiresAt: it.ExpiresAt})
	if err != nil {
		logx.Ctx(ctx).Error().Err(err).Msg("provider failed to create dynamic QR")
		return Intent{}, errNoDynamic
	}
	it.QRString = qr.QRString
	err = s.pool.QueryRow(ctx, `
		insert into payments.payment_intent (id, business_id, outlet_id, device_id, member_id, shift_id, provider, provider_ref,
			amount, note, qr_string, expires_at, client_request_id)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) returning created_at`,
		it.ID, dev.BusinessID, dev.OutletID, dev.ID, cashier.MemberID, shiftID, s.provider, qr.ProviderRef,
		it.Amount, it.Note, it.QRString, it.ExpiresAt, in.ClientRequestID).Scan(&it.CreatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return s.byClientRequest(ctx, dev.ID, in.ClientRequestID)
	}
	return it, err
}

// Get returns an intent of this device (the app polls it as a fallback).
func (s *Intents) Get(ctx context.Context, id string) (Intent, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Intent{}, httpx.ErrUnauthorized
	}
	return s.one(ctx, `where id = $1 and device_id = $2`, id, dev.ID)
}

// Cancel stops showing a QR. A payment that still arrives is recorded as
// paid_late, because the money did move.
func (s *Intents) Cancel(ctx context.Context, id string) (Intent, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Intent{}, httpx.ErrUnauthorized
	}
	tag, err := s.pool.Exec(ctx, `update payments.payment_intent set status = 'cancelled' where id = $1 and device_id = $2 and status = 'pending'`, id, dev.ID)
	if err != nil {
		return Intent{}, err
	}
	it, err := s.Get(ctx, id)
	if err == nil && tag.RowsAffected() == 0 && it.Status != "cancelled" {
		return it, httpx.NewError(http.StatusConflict, "not_pending", fmt.Sprintf("intent is %s", it.Status))
	}
	return it, err
}

const intentCols = `id, outlet_id, amount, note, qr_string, status, expires_at, paid_at, coalesce(payment_id, ''), created_at`

func (s *Intents) one(ctx context.Context, where string, args ...any) (Intent, error) {
	var it Intent
	err := s.pool.QueryRow(ctx, `select `+intentCols+` from payments.payment_intent `+where, args...).
		Scan(&it.ID, &it.OutletID, &it.Amount, &it.Note, &it.QRString, &it.Status, &it.ExpiresAt, &it.PaidAt, &it.PaymentID, &it.CreatedAt)
	if db.IsNoRows(err) {
		return it, httpx.ErrNotFound
	}
	return it, err
}

func (s *Intents) byClientRequest(ctx context.Context, deviceID, clientRequestID string) (Intent, error) {
	return s.one(ctx, `where device_id = $1 and client_request_id = $2`, deviceID, clientRequestID)
}

func (s *Intents) RegisterCashier(g *echo.Group) {
	g.POST("/payment-intents", func(c echo.Context) error {
		var in NewIntent
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		it, err := s.Create(c.Request().Context(), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, it)
	})
}

func (s *Intents) RegisterDevice(g *echo.Group) {
	g.GET("/payment-intents/:id", func(c echo.Context) error {
		it, err := s.Get(c.Request().Context(), c.Param("id"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, it)
	})
	g.POST("/payment-intents/:id/cancel", func(c echo.Context) error {
		it, err := s.Cancel(c.Request().Context(), c.Param("id"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, it)
	})
}

// recordDynamic handles a paid webhook that refers to one of our intents.
func (w *ProcessWebhookWorker) recordDynamic(ctx context.Context, tx pgx.Tx, provider, eventID string, pp *PaidPayment) error {
	var (
		businessID, outletID, deviceID, memberID, shiftID, note, status string
		amount                                                          int64
	)
	err := tx.QueryRow(ctx, `
		select business_id, outlet_id, device_id, member_id, shift_id, note, status, amount
		from payments.payment_intent where id = $1 and provider = $2 for update`, pp.IntentID, provider).
		Scan(&businessID, &outletID, &deviceID, &memberID, &shiftID, &note, &status, &amount)
	if db.IsNoRows(err) {
		logx.Ctx(ctx).Error().Str("intent_id", pp.IntentID).Msg("payment for unknown intent")
		return w.fail(ctx, tx, eventID, "unknown_intent")
	}
	if err != nil {
		return err
	}
	if pp.Amount != amount {
		// Record what was actually paid; flag it for ops.
		logx.Ctx(ctx).Warn().Str("intent_id", pp.IntentID).Int64("expected", amount).Int64("paid", pp.Amount).Msg("paid amount differs from intent")
	}
	ev := contracts.PaymentConfirmed{
		PaymentID: ids.New("pay"), BusinessID: businessID, OutletID: outletID, AnnounceOutletIDs: []string{outletID},
		Source: "qris_dynamic", Amount: pp.Amount, Issuer: pp.Issuer, PaidAt: pp.PaidAt.UTC(),
		IntentID: pp.IntentID, DeviceID: deviceID, MemberID: memberID, ShiftID: shiftID, Note: note,
	}
	inserted, err := w.insertPayment(ctx, tx, provider, eventID, pp, ev, "")
	if err != nil || !inserted {
		return err
	}
	newStatus := "paid"
	if status != "pending" {
		newStatus = "paid_late" // expired or cancelled, but the money moved
	}
	if _, err := tx.Exec(ctx, `update payments.payment_intent set status = $2, paid_at = $3, payment_id = $4 where id = $1`,
		pp.IntentID, newStatus, ev.PaidAt, ev.PaymentID); err != nil {
		return err
	}
	if w.onPaid == nil {
		return nil
	}
	return w.onPaid(ctx, tx, ev)
}

// ExpireIntentsArgs is a periodic job that closes unpaid intents.
type ExpireIntentsArgs struct{}

func (ExpireIntentsArgs) Kind() string { return "payments.expire_intents" }

type ExpireIntentsWorker struct {
	river.WorkerDefaults[ExpireIntentsArgs]
	pool *pgxpool.Pool
}

func NewExpireIntentsWorker(pool *pgxpool.Pool) *ExpireIntentsWorker {
	return &ExpireIntentsWorker{pool: pool}
}

func (w *ExpireIntentsWorker) Work(ctx context.Context, job *river.Job[ExpireIntentsArgs]) error {
	ctx = queue.JobContext(ctx, queue.Meta{}, job.ID, job.Kind)
	tag, err := w.pool.Exec(ctx, `update payments.payment_intent set status = 'expired' where status = 'pending' and expires_at < now()`)
	if err == nil && tag.RowsAffected() > 0 {
		logx.Ctx(ctx).Info().Int64("expired", tag.RowsAffected()).Msg("payment intents expired")
	}
	return err
}
