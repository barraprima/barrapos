package payments

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/queue"
)

// ProcessWebhookArgs is the job ingress enqueues for each new webhook.
type ProcessWebhookArgs struct {
	EventID string `json:"event_id"`
	queue.Meta
}

func (ProcessWebhookArgs) Kind() string { return "payments.process_webhook" }

// ProcessWebhookWorker turns a stored webhook into a payment and
// publishes PaymentConfirmed, all in one transaction.
type ProcessWebhookWorker struct {
	river.WorkerDefaults[ProcessWebhookArgs]
	pool      *pgxpool.Pool
	providers Registry
	onPaid    contracts.PaymentConfirmedHandler
}

func NewProcessWebhookWorker(pool *pgxpool.Pool, providers Registry, onPaid contracts.PaymentConfirmedHandler) *ProcessWebhookWorker {
	return &ProcessWebhookWorker{pool: pool, providers: providers, onPaid: onPaid}
}

func (w *ProcessWebhookWorker) Work(ctx context.Context, job *river.Job[ProcessWebhookArgs]) error {
	ctx = queue.JobContext(ctx, job.Args.Meta, job.ID, job.Kind)
	ctx = logx.With(ctx, map[string]string{"webhook_event_id": job.Args.EventID})

	return db.InTx(ctx, w.pool, func(tx pgx.Tx) error {
		var (
			provider, accountID string
			body                []byte
			done                bool
		)
		err := tx.QueryRow(ctx, `
			select provider, coalesce(account_id, ''), body, processed_at is not null
			from payments.webhook_event where id = $1 for update`, job.Args.EventID).
			Scan(&provider, &accountID, &body, &done)
		if err != nil {
			return fmt.Errorf("load event: %w", err)
		}
		if done {
			return nil
		}
		p, ok := w.providers[provider]
		if !ok {
			return w.fail(ctx, tx, job.Args.EventID, "unknown_provider")
		}
		ev, err := p.ParseWebhook(body)
		if err != nil {
			return w.fail(ctx, tx, job.Args.EventID, "parse: "+err.Error())
		}

		switch ev.Kind {
		case KindPaymentPaid:
			if err := w.recordPaid(ctx, tx, provider, accountID, job.Args.EventID, ev.Payment); err != nil {
				return err
			}
		default:
			logx.Ctx(ctx).Info().Str("kind", ev.Kind).Msg("webhook kind ignored")
		}
		// fail() may already have closed the event with an error; keep it.
		_, err = tx.Exec(ctx, `update payments.webhook_event set processed_at = now() where id = $1 and processed_at is null`, job.Args.EventID)
		return err
	})
}

func (w *ProcessWebhookWorker) recordPaid(ctx context.Context, tx pgx.Tx, provider, accountID, eventID string, pp *PaidPayment) error {
	if pp.IntentID != "" {
		return w.recordDynamic(ctx, tx, provider, accountID, eventID, pp)
	}
	var (
		qrID, businessID, scope string
		outletID                *string
		announce                []string
	)
	// The QR is matched by its reference within the account. When the
	// provider sends no reference and the account has exactly one static
	// QR, that QR is the one paid.
	err := tx.QueryRow(ctx, `
		with c as (
			select id, business_id, scope, outlet_id, announce_outlet_ids, provider_qr_ref
			from payments.static_qr
			where provider = $1 and coalesce(account_id, '') = $2
		)
		select id, business_id, scope, outlet_id, announce_outlet_ids from c
		where provider_qr_ref = $3 or ($3 = '' and (select count(*) from c) = 1)`, provider, accountID, pp.QRRef).
		Scan(&qrID, &businessID, &scope, &outletID, &announce)
	if db.IsNoRows(err) {
		// Never dropped: stays in webhook_event with an error for ops.
		logx.Ctx(ctx).Error().Str("qr_ref", pp.QRRef).Msg("payment for unknown static QR")
		return w.fail(ctx, tx, eventID, "unknown_qr_ref")
	}
	if err != nil {
		return err
	}

	ev := contracts.PaymentConfirmed{
		PaymentID: ids.New("pay"), BusinessID: businessID, Source: "qris_static",
		Amount: pp.Amount, Issuer: pp.Issuer, PaidAt: pp.PaidAt.UTC(),
	}
	if scope == "outlet" && outletID != nil {
		ev.OutletID = *outletID
		ev.AnnounceOutletIDs = []string{*outletID}
	} else {
		ev.AnnounceOutletIDs = announce
	}
	inserted, err := w.insertPayment(ctx, tx, provider, eventID, pp, ev, qrID)
	if err != nil || !inserted || w.onPaid == nil {
		return err
	}
	return w.onPaid(ctx, tx, ev)
}

// insertPayment stores the payment once per provider transaction. It
// returns false when the transaction was already recorded.
func (w *ProcessWebhookWorker) insertPayment(ctx context.Context, tx pgx.Tx, provider, eventID string, pp *PaidPayment, ev contracts.PaymentConfirmed, staticQRID string) (bool, error) {
	var inserted string
	err := tx.QueryRow(ctx, `
		insert into payments.payment
			(id, business_id, outlet_id, provider, provider_tx_id, source, amount, issuer, paid_at, static_qr_id, intent_id, webhook_event_id)
		values ($1, $2, nullif($3, ''), $4, $5, $6, $7, nullif($8, ''), $9, nullif($10, ''), nullif($11, ''), $12)
		on conflict (provider, provider_tx_id) do nothing
		returning id`,
		ev.PaymentID, ev.BusinessID, ev.OutletID, provider, pp.ProviderTxID, ev.Source,
		ev.Amount, ev.Issuer, ev.PaidAt, staticQRID, ev.IntentID, eventID).Scan(&inserted)
	if db.IsNoRows(err) {
		// Same transaction reported again under a new event id.
		logx.Ctx(ctx).Info().Str("provider_tx_id", pp.ProviderTxID).Msg("payment already recorded")
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("insert payment: %w", err)
	}
	logx.Ctx(ctx).Info().
		Str("payment_id", ev.PaymentID).Str("business_id", ev.BusinessID).Str("outlet_id", ev.OutletID).
		Str("source", ev.Source).Int64("amount", ev.Amount).Msg("payment confirmed")
	return true, nil
}

func (w *ProcessWebhookWorker) fail(ctx context.Context, tx pgx.Tx, eventID, reason string) error {
	_, err := tx.Exec(ctx, `update payments.webhook_event set processed_at = now(), error = $2 where id = $1`, eventID, reason)
	return err
}
