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
	ID       string `json:"id"`
	OutletID string `json:"outlet_id"`
	Amount   int64  `json:"amount"`
	Note     string `json:"note,omitempty"`
	QRString string `json:"qr_string"`
	// QRImageURL is a PNG of the QR, set when the provider gives no
	// string (the app then shows the image).
	QRImageURL string     `json:"qr_image_url,omitempty"`
	Status     string     `json:"status"`
	ExpiresAt  time.Time  `json:"expires_at"`
	PaidAt     *time.Time `json:"paid_at,omitempty"`
	PaymentID  string     `json:"payment_id,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type Intents struct {
	pool      *pgxpool.Pool
	providers Registry
	accounts  *Accounts
	queue     func() *queue.Client
	// fallback is used when the outlet has no connected account: the
	// sandbox in dev, empty in production (dynamic QRIS unavailable).
	fallback string
	shifts   ShiftLookup
	ttl      time.Duration
}

func NewIntents(pool *pgxpool.Pool, providers Registry, accounts *Accounts, q func() *queue.Client, fallback string, shifts ShiftLookup, ttl time.Duration) *Intents {
	if ttl <= 0 {
		ttl = DefaultIntentTTL
	}
	return &Intents{pool: pool, providers: providers, accounts: accounts, queue: q, fallback: fallback, shifts: shifts, ttl: ttl}
}

type NewIntent struct {
	Amount          int64  `json:"amount"`
	Note            string `json:"note"`
	ClientRequestID string `json:"client_request_id"`
	// OrderID links a Pro order (set by the orders module, never by the client).
	OrderID string `json:"-"`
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
	m, err := s.accounts.methods(ctx, dev.BusinessID, dev.OutletID)
	if err != nil {
		return Intent{}, err
	}
	if !m.Dynamic {
		return Intent{}, httpx.NewError(409, "payment_disabled", "QRIS dinamis dinonaktifkan untuk outlet ini.")
	}
	shiftID, err := s.shifts.OpenShiftID(ctx, dev.ID)
	if err != nil {
		return Intent{}, err
	}
	provider, creds, found, err := s.accounts.ForOutlet(ctx, dev.BusinessID, dev.OutletID)
	if err != nil {
		return Intent{}, err
	}
	accountID := ""
	if found {
		accountID = creds.AccountID
	} else {
		provider = s.fallback
	}
	p, ok := s.providers[provider].(DynamicQRProvider)
	if !ok {
		return Intent{}, errNoDynamic
	}
	it := Intent{ID: ids.New("pin"), OutletID: dev.OutletID, Amount: in.Amount, Note: in.Note, Status: "pending",
		ExpiresAt: time.Now().Add(s.ttl).UTC()}
	qr, err := p.CreateDynamicQR(ctx, creds, DynamicQRRequest{ExternalID: it.ID, Amount: it.Amount, ExpiresAt: it.ExpiresAt})
	if err != nil {
		logx.Ctx(ctx).Error().Err(err).Str("provider", provider).Msg("provider failed to create dynamic QR")
		return Intent{}, errNoDynamic
	}
	it.QRString, it.QRImageURL = qr.QRString, qr.QRImageURL
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
		insert into payments.payment_intent (id, business_id, outlet_id, device_id, member_id, shift_id, provider, provider_ref,
			amount, note, qr_string, qr_image_url, expires_at, client_request_id, account_id, order_id)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, nullif($15, ''), nullif($16, '')) returning created_at`,
			it.ID, dev.BusinessID, dev.OutletID, dev.ID, cashier.MemberID, shiftID, provider, qr.ProviderRef,
			it.Amount, it.Note, it.QRString, it.QRImageURL, it.ExpiresAt, in.ClientRequestID, accountID, in.OrderID).Scan(&it.CreatedAt)
		if err == nil && provider == "doku" {
			_, err = s.queue().InsertTx(ctx, tx, QueryDOKUArgs{IntentID: it.ID, Meta: queue.MetaFrom(ctx)}, &river.InsertOpts{ScheduledAt: time.Now().Add(3 * time.Second)})
		}
		return err
	})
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
	var tag pgconn.CommandTag
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		tag, err = tx.Exec(ctx, `update payments.payment_intent set status = 'cancelled' where id = $1 and device_id = $2 and status = 'pending'`, id, dev.ID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		// Void the QR at the provider too, so it can no longer be paid.
		_, err = s.queue().InsertTx(ctx, tx, CancelProviderQRArgs{IntentID: id, Meta: queue.MetaFrom(ctx)}, &river.InsertOpts{MaxAttempts: 5})
		return err
	})
	if err != nil {
		return Intent{}, err
	}
	it, err := s.Get(ctx, id)
	if err == nil && tag.RowsAffected() == 0 && it.Status != "cancelled" {
		return it, httpx.NewError(http.StatusConflict, "not_pending", fmt.Sprintf("intent is %s", it.Status))
	}
	return it, err
}

const intentCols = `id, outlet_id, amount, note, qr_string, qr_image_url, status, expires_at, paid_at, coalesce(payment_id, ''), created_at`

func (s *Intents) one(ctx context.Context, where string, args ...any) (Intent, error) {
	var it Intent
	err := s.pool.QueryRow(ctx, `select `+intentCols+` from payments.payment_intent `+where, args...).
		Scan(&it.ID, &it.OutletID, &it.Amount, &it.Note, &it.QRString, &it.QRImageURL, &it.Status, &it.ExpiresAt, &it.PaidAt, &it.PaymentID, &it.CreatedAt)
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
func (w *ProcessWebhookWorker) recordDynamic(ctx context.Context, tx pgx.Tx, provider, accountID, eventID string, pp *PaidPayment) error {
	var (
		businessID, outletID, deviceID, memberID, shiftID, note, status, orderID string
		amount                                                                   int64
	)
	err := tx.QueryRow(ctx, `
		select business_id, outlet_id, device_id, member_id, shift_id, note, status, amount, coalesce(order_id, '')
		from payments.payment_intent where id = $1 and provider = $2 and coalesce(account_id, '') = $3 for update`, pp.IntentID, provider, accountID).
		Scan(&businessID, &outletID, &deviceID, &memberID, &shiftID, &note, &status, &amount, &orderID)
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
		IntentID: pp.IntentID, DeviceID: deviceID, MemberID: memberID, ShiftID: shiftID, Note: note, OrderRef: orderID,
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

// CancelProviderQRArgs voids a cancelled intent's QR at the provider.
type CancelProviderQRArgs struct {
	IntentID string `json:"intent_id"`
	queue.Meta
}

func (CancelProviderQRArgs) Kind() string { return "payments.cancel_provider_qr" }

type CancelProviderQRWorker struct {
	river.WorkerDefaults[CancelProviderQRArgs]
	pool      *pgxpool.Pool
	providers Registry
	accounts  *Accounts
}

func NewCancelProviderQRWorker(pool *pgxpool.Pool, providers Registry, accounts *Accounts) *CancelProviderQRWorker {
	return &CancelProviderQRWorker{pool: pool, providers: providers, accounts: accounts}
}

func (w *CancelProviderQRWorker) Work(ctx context.Context, job *river.Job[CancelProviderQRArgs]) error {
	ctx = queue.JobContext(ctx, job.Args.Meta, job.ID, job.Kind)
	var provider, accountID, ref string
	err := w.pool.QueryRow(ctx, `select provider, coalesce(account_id, ''), provider_ref from payments.payment_intent where id = $1`, job.Args.IntentID).
		Scan(&provider, &accountID, &ref)
	if err != nil {
		return err
	}
	p, ok := w.providers[provider].(DynamicQRProvider)
	if !ok {
		return nil
	}
	var creds *Credentials
	if accountID != "" {
		if creds, _, err = w.accounts.Credentials(ctx, provider, accountID); err != nil {
			return err
		}
	}
	err = p.CancelDynamicQR(ctx, creds, job.Args.IntentID, ref)
	if errors.Is(err, ErrCancelNotAllowed) {
		logx.Ctx(ctx).Warn().Str("intent_id", job.Args.IntentID).Msg("provider does not allow cancel; QR expires on its own")
		return nil
	}
	if err != nil {
		logx.Ctx(ctx).Warn().Err(err).Str("intent_id", job.Args.IntentID).Msg("provider cancel failed; will retry")
		return err
	}
	return nil
}

// PendingOrderQR returns only a cashier-issued code for the exact unpaid balance.
func (s *Intents) PendingOrderQR(ctx context.Context, orderID string, due int64) (string, error) {
	var code string
	err := s.pool.QueryRow(ctx, `select coalesce((select qr_string from payments.payment_intent
 where order_id=$1 and amount=$2 and status='pending' and expires_at>now()+interval '10 seconds'
 order by created_at desc limit 1),'')`, orderID, due).Scan(&code)
	return code, err
}
