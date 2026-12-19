package payments

import (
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

// Register adds the webhook routes. Providers with per-merchant accounts
// (Midtrans) use the second form; the account id picks the key that
// verifies the signature.
func (in *Ingress) Register(e *echo.Echo) {
	e.POST("/hooks/:provider/payment", in.handle)
	e.POST("/hooks/:provider/:account_id/payment", in.handle)
}

func (in *Ingress) handle(c echo.Context) error {
	ctx := c.Request().Context()
	p, ok := in.providers[c.Param("provider")]
	accountID := c.Param("account_id")
	if !ok || p.NeedsAccount() != (accountID != "") {
		return httpx.ErrNotFound
	}
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxWebhookBody))
	if err != nil {
		return httpx.BadRequest("cannot read body")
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
	if err := p.VerifyWebhook(creds, c.Request().Header, body); err != nil {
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
	eventID := ids.New("whe")
	duplicate := false
	err = db.InTx(ctx, in.pool, func(tx pgx.Tx) error {
		var stored string
		err := tx.QueryRow(ctx, `
			insert into payments.webhook_event (id, provider, provider_event_id, kind, body, request_id, account_id)
			values ($1, $2, $3, $4, $5, $6, nullif($7, ''))
			on conflict (provider, provider_event_id) do nothing
			returning id`, eventID, p.Name(), ev.EventID, ev.Kind, body, requestid.From(ctx), accountID).Scan(&stored)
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
	if err != nil {
		if errors.Is(err, ErrBadSignature) {
			return httpx.ErrUnauthorized
		}
		return err
	}
	if duplicate {
		logx.Ctx(ctx).Info().Msg("duplicate webhook ignored")
		return c.JSON(http.StatusOK, map[string]string{"status": "duplicate"})
	}
	logx.Ctx(ctx).Info().Str("webhook_event_id", eventID).Str("kind", ev.Kind).Msg("webhook accepted")
	return c.JSON(http.StatusOK, map[string]string{"status": "accepted", "id": eventID})
}
