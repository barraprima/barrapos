package payments

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/barraprima/barrapos/backend/internal/platform/queue"
)

type QueryDOKUArgs struct {
	IntentID string `json:"intent_id"`
	queue.Meta
}

func (QueryDOKUArgs) Kind() string { return "payments.query_doku" }

type QueryDOKUWorker struct {
	river.WorkerDefaults[QueryDOKUArgs]
	pool     *pgxpool.Pool
	accounts *Accounts
	provider *DOKU
	queue    func() *queue.Client
}

func NewQueryDOKUWorker(pool *pgxpool.Pool, accounts *Accounts, provider *DOKU, q func() *queue.Client) *QueryDOKUWorker {
	return &QueryDOKUWorker{pool: pool, accounts: accounts, provider: provider, queue: q}
}

func (d *DOKU) query(ctx context.Context, c *Credentials, id, ref string, amount int64) (WebhookEvent, []byte, error) {
	data, err := d.post(ctx, c, "qr-mpm-query", map[string]string{
		"originalReferenceNo": ref, "originalPartnerReferenceNo": id, "merchantId": c.MerchantID, "serviceCode": "47",
	})
	if err != nil {
		return WebhookEvent{}, nil, err
	}
	ev, err := d.ParseWebhook(data)
	if err != nil {
		return WebhookEvent{}, nil, err
	}
	if p := ev.Payment; p != nil && (p.IntentID != id || p.ProviderTxID != ref || p.Amount != amount) {
		return WebhookEvent{}, nil, errors.New("DOKU payment does not match intent")
	}
	return ev, data, nil
}

// Query outside a DB transaction. Keep checking cancelled intents until expiry
// so payments that race a cancellation still enter the paid_late flow.
func (w *QueryDOKUWorker) Work(ctx context.Context, job *river.Job[QueryDOKUArgs]) error {
	ctx = queue.JobContext(ctx, job.Args.Meta, job.ID, job.Kind)
	id := job.Args.IntentID
	var accountID, ref, status string
	var amount int64
	var expires time.Time
	err := w.pool.QueryRow(ctx, `select account_id,provider_ref,status,amount,expires_at
        from payments.payment_intent where id = $1 and provider = 'doku'`, id).Scan(&accountID, &ref, &status, &amount, &expires)
	if err != nil {
		return err
	}
	if status == "paid" || status == "paid_late" {
		return nil
	}
	creds, _, err := w.accounts.Credentials(ctx, "doku", accountID)
	if err != nil {
		return err
	}
	ev, data, err := w.provider.query(ctx, creds, id, ref, amount)
	if err != nil {
		return err
	}
	if ev.Payment != nil {
		in := NewIngress(w.pool, w.queue(), w.accounts.providers, w.accounts)
		_, _, err = in.store(ctx, "doku", accountID, ev, data)
		return err
	}
	if time.Now().After(expires.Add(time.Minute)) {
		return nil
	}
	if status != "pending" || time.Now().After(expires) {
		return river.JobSnooze(15 * time.Second)
	}
	return river.JobSnooze(5 * time.Second)
}
