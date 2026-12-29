package payments

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/queue"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

const maxWebhookBody = 1 << 20

// Ingress receives aggregator webhooks. It only verifies, stores and
// enqueues, so it stays fast and has no dependency but Postgres.
type Ingress struct {
	pool      *pgxpool.Pool
	queue     *queue.Client
	providers Registry
	accounts  *Accounts
}

func NewIngress(pool *pgxpool.Pool, q *queue.Client, providers Registry, accounts *Accounts) *Ingress {
	return &Ingress{pool: pool, queue: q, providers: providers, accounts: accounts}
}

// AccountRouter is implemented by providers with per-merchant accounts:
// it reads what identifies the account from a notification.
type AccountRouter interface {
	WebhookAccountHint(body []byte) (merchantID, orderID string)
}

// Register adds the webhook routes. Every provider has one URL,
// /hooks/{provider}/payment; for per-merchant accounts (Midtrans) the
// account is found from the notification. The older per-account form
// /hooks/{provider}/{account_id}/payment still works.
func (in *Ingress) Register(e *echo.Echo) {
	e.POST("/hooks/:provider/payment", in.handle)
	e.POST("/hooks/:provider/:account_id/payment", in.handle)
}

// resolveAccount finds the account of a notification on the shared URL:
// the account of our payment intent (dynamic QRIS), else the active
// account of that merchant (static QRIS).
func (in *Ingress) resolveAccount(ctx context.Context, p Provider, body []byte) (string, error) {
	r, ok := p.(AccountRouter)
	if !ok {
		return "", httpx.ErrNotFound
	}
	merchantID, orderID := r.WebhookAccountHint(body)
	var id string
	if orderID != "" {
		err := in.pool.QueryRow(ctx, `select coalesce(account_id, '') from payments.payment_intent where id = $1 and provider = $2`,
			orderID, p.Name()).Scan(&id)
		if err != nil && !db.IsNoRows(err) {
			return "", err
		}
		if id != "" {
			return id, nil
		}
	}
	if merchantID == "" {
		return "", httpx.ErrNotFound
	}
	err := in.pool.QueryRow(ctx, `select id from payments.provider_account
		where provider = $1 and merchant_id = $2 and disabled_at is null order by created_at limit 1`, p.Name(), merchantID).Scan(&id)
	if db.IsNoRows(err) {
		return "", httpx.ErrNotFound
	}
	return id, err
}

func (in *Ingress) handle(c echo.Context) error {
	ctx := c.Request().Context()
	p, ok := in.providers[c.Param("provider")]
	accountID := c.Param("account_id")
	verifier, accepts := p.(WebhookVerifier)
	if !ok || !accepts || (!p.NeedsAccount() && accountID != "") {
		return httpx.ErrNotFound
	}
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxWebhookBody))
	if err != nil {
		return httpx.BadRequest("cannot read body")
	}
	if p.NeedsAccount() && accountID == "" {
		if accountID, err = in.resolveAccount(ctx, p, body); err != nil {
			if errors.Is(err, httpx.ErrNotFound) {
				logx.Ctx(ctx).Warn().Str("provider", p.Name()).Msg("webhook for no known account")
			}
			return err
		}
	}
	var creds *Credentials
	if accountID != "" {
		creds, _, err = in.accounts.Credentials(ctx, p.Name(), accountID)
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		ctx = logx.With(ctx, map[string]string{"account_id": accountID})
	}
	if err := verifier.VerifyWebhook(creds, c.Request().Header, body); err != nil {
		logx.Ctx(ctx).Warn().Str("provider", p.Name()).Msg("webhook signature rejected")
		return httpx.ErrUnauthorized
	}
	ev, err := p.ParseWebhook(body)
	if err != nil {
		// Signed but unreadable: 400 so the provider shows the failure; the
		// gap detector and reconciliation recover the payment later.
		logx.Ctx(ctx).Error().Err(err).Str("provider", p.Name()).Msg("webhook parse failed")
		return httpx.BadRequest("unreadable webhook")
	}

	ctx = logx.With(ctx, map[string]string{"provider": p.Name(), "provider_event_id": ev.EventID})
	eventID, duplicate, err := in.store(ctx, p.Name(), accountID, ev, body)
	if err != nil {
		return err
	}
	if duplicate {
		logx.Ctx(ctx).Info().Msg("duplicate webhook ignored")
		return c.JSON(http.StatusOK, map[string]string{"status": "duplicate"})
	}
	logx.Ctx(ctx).Info().Str("webhook_event_id", eventID).Str("kind", ev.Kind).Msg("webhook accepted")
	return c.JSON(http.StatusOK, map[string]string{"status": "accepted", "id": eventID})
}

// store persists a verified notification or a trusted provider query result.
func (in *Ingress) store(ctx context.Context, provider, accountID string, ev WebhookEvent, body []byte) (string, bool, error) {
	eventID := ids.New("whe")
	duplicate := false
	err := db.InTx(ctx, in.pool, func(tx pgx.Tx) error {
		var stored string
		err := tx.QueryRow(ctx, `
			insert into payments.webhook_event (id, provider, provider_event_id, kind, body, request_id, account_id)
			values ($1, $2, $3, $4, $5, $6, nullif($7, ''))
			on conflict (provider, coalesce(account_id, ''), provider_event_id) do nothing
			returning id`, eventID, provider, ev.EventID, ev.Kind, body, requestid.From(ctx), accountID).Scan(&stored)
		if db.IsNoRows(err) {
			duplicate = true
			return nil
		}
		if err != nil {
			return err
		}
		_, err = in.queue.InsertTx(ctx, tx, ProcessWebhookArgs{EventID: eventID, Meta: queue.MetaFrom(ctx)}, nil)
		return err
	})
	return eventID, duplicate, err
}
