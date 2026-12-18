// Package push delivers announcements and order events to outlet devices
// and tracks every delivery until the device acknowledges it.
package push

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/queue"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

// Channel is the Postgres NOTIFY channel for new or re-sent deliveries.
const Channel = "push_delivery"

// Target is a device that should receive an announcement.
type Target struct {
	DeviceID   string
	BusinessID string
	OutletID   string
}

// DeviceDirectory is implemented by the device module.
type DeviceDirectory interface {
	AnnounceTargets(ctx context.Context, outletIDs []string) ([]Target, error)
}

// Waker sends a wake-up push (FCM) next to the WebSocket delivery.
type Waker interface {
	Wake(ctx context.Context, deviceID, deliveryID string) error
}

// LogWaker only logs. It stands in until FCM credentials are configured.
type LogWaker struct{}

func (LogWaker) Wake(ctx context.Context, deviceID, deliveryID string) error {
	logx.Ctx(ctx).Debug().Str("device_id", deviceID).Str("delivery_id", deliveryID).Msg("fcm wake skipped (not configured)")
	return nil
}

// PaymentAnnouncement is what the device receives and speaks.
type PaymentAnnouncement struct {
	Type       string    `json:"type"` // "payment"
	DeliveryID string    `json:"delivery_id"`
	PaymentID  string    `json:"payment_id"`
	OutletID   string    `json:"outlet_id,omitempty"`
	Amount     int64     `json:"amount"`
	Method     string    `json:"method"`
	Issuer     string    `json:"issuer,omitempty"`
	PaidAt     time.Time `json:"paid_at"`
	OrderRef   string    `json:"order_ref,omitempty"`
	IntentID   string    `json:"intent_id,omitempty"`
	Speak      bool      `json:"speak"`
	RequestID  string    `json:"request_id"`
}

// AnnouncePaymentArgs is enqueued when a payment is confirmed.
type AnnouncePaymentArgs struct {
	Event contracts.PaymentConfirmed `json:"event"`
	queue.Meta
}

func (AnnouncePaymentArgs) Kind() string { return "push.announce_payment" }

// OnPaymentConfirmed subscribes push to PaymentConfirmed: it enqueues the
// announcement in the payment's own transaction.
func OnPaymentConfirmed(q *queue.Client) contracts.PaymentConfirmedHandler {
	return func(ctx context.Context, tx pgx.Tx, e contracts.PaymentConfirmed) error {
		_, err := q.InsertTx(ctx, tx, AnnouncePaymentArgs{Event: e, Meta: queue.MetaFrom(ctx)}, nil)
		return err
	}
}

// CheckAckArgs re-sends a delivery that has not been acknowledged.
type CheckAckArgs struct {
	DeliveryID string `json:"delivery_id"`
	Attempt    int    `json:"attempt"`
	queue.Meta
}

func (CheckAckArgs) Kind() string { return "push.check_ack" }

type Settings struct {
	AckTimeout time.Duration
	MaxResends int
}

// AnnounceWorker creates one delivery per target device and notifies the
// push gateways.
type AnnounceWorker struct {
	river.WorkerDefaults[AnnouncePaymentArgs]
	pool    *pgxpool.Pool
	queue   func() *queue.Client
	devices DeviceDirectory
	waker   Waker
	cfg     Settings
}

func NewAnnounceWorker(pool *pgxpool.Pool, q func() *queue.Client, devices DeviceDirectory, waker Waker, cfg Settings) *AnnounceWorker {
	return &AnnounceWorker{pool: pool, queue: q, devices: devices, waker: waker, cfg: cfg}
}

func (w *AnnounceWorker) Work(ctx context.Context, job *river.Job[AnnouncePaymentArgs]) error {
	ctx = queue.JobContext(ctx, job.Args.Meta, job.ID, job.Kind)
	e := job.Args.Event
	ctx = logx.With(ctx, map[string]string{"payment_id": e.PaymentID, "business_id": e.BusinessID, "outlet_id": e.OutletID})

	targets, err := w.devices.AnnounceTargets(ctx, e.AnnounceOutletIDs)
	if err != nil {
		return fmt.Errorf("list devices: %w", err)
	}
	if len(targets) == 0 {
		logx.Ctx(ctx).Warn().Strs("outlets", e.AnnounceOutletIDs).Msg("no device to announce payment")
		return nil
	}

	var created []string
	var createdDevices []string
	err = db.InTx(ctx, w.pool, func(tx pgx.Tx) error {
		created, createdDevices = nil, nil
		for _, t := range targets {
			a := PaymentAnnouncement{
				Type: "payment", DeliveryID: ids.New("dlv"), PaymentID: e.PaymentID, OutletID: e.OutletID,
				Amount: e.Amount, Method: e.Source, Issuer: e.Issuer, PaidAt: e.PaidAt,
				OrderRef: e.OrderRef, IntentID: e.IntentID, Speak: true, RequestID: requestid.From(ctx),
			}
			payload, err := json.Marshal(a)
			if err != nil {
				return err
			}
			var id string
			err = tx.QueryRow(ctx, `
				insert into push.delivery (id, business_id, device_id, kind, ref_id, payload, request_id)
				values ($1, $2, $3, 'payment', $4, $5, $6)
				on conflict (device_id, kind, ref_id) do nothing
				returning id`, a.DeliveryID, t.BusinessID, t.DeviceID, e.PaymentID, payload, a.RequestID).Scan(&id)
			if db.IsNoRows(err) {
				continue // already delivered to this device (job retried)
			}
			if err != nil {
				return err
			}
			if err := notify(ctx, tx, id, t.DeviceID); err != nil {
				return err
			}
			_, err = w.queue().InsertTx(ctx, tx, CheckAckArgs{DeliveryID: id, Attempt: 1, Meta: queue.MetaFrom(ctx)},
				&river.InsertOpts{ScheduledAt: time.Now().Add(w.cfg.AckTimeout)})
			if err != nil {
				return err
			}
			created = append(created, id)
			createdDevices = append(createdDevices, t.DeviceID)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for i, id := range created {
		_ = w.waker.Wake(ctx, createdDevices[i], id)
	}
	logx.Ctx(ctx).Info().Int("deliveries", len(created)).Msg("announcement queued")
	return nil
}

// CheckAckWorker re-sends until the device acknowledges, then gives up and
// marks the delivery failed so the owner can be alerted.
type CheckAckWorker struct {
	river.WorkerDefaults[CheckAckArgs]
	pool  *pgxpool.Pool
	queue func() *queue.Client
	waker Waker
	cfg   Settings
}

func NewCheckAckWorker(pool *pgxpool.Pool, q func() *queue.Client, waker Waker, cfg Settings) *CheckAckWorker {
	return &CheckAckWorker{pool: pool, queue: q, waker: waker, cfg: cfg}
}

func (w *CheckAckWorker) Work(ctx context.Context, job *river.Job[CheckAckArgs]) error {
	ctx = queue.JobContext(ctx, job.Args.Meta, job.ID, job.Kind)
	ctx = logx.With(ctx, map[string]string{"delivery_id": job.Args.DeliveryID})

	var resent string
	err := db.InTx(ctx, w.pool, func(tx pgx.Tx) error {
		var status, deviceID string
		err := tx.QueryRow(ctx, `select status, device_id from push.delivery where id = $1 for update`, job.Args.DeliveryID).Scan(&status, &deviceID)
		if err != nil {
			return err
		}
		if status == "acked" || status == "failed" {
			return nil
		}
		if job.Args.Attempt > w.cfg.MaxResends {
			_, err := tx.Exec(ctx, `update push.delivery set status = 'failed' where id = $1`, job.Args.DeliveryID)
			logx.Ctx(ctx).Warn().Str("device_id", deviceID).Int("resends", w.cfg.MaxResends).Msg("announcement not acknowledged; device unhealthy")
			return err
		}
		if _, err := tx.Exec(ctx, `update push.delivery set attempts = attempts + 1 where id = $1`, job.Args.DeliveryID); err != nil {
			return err
		}
		if err := notify(ctx, tx, job.Args.DeliveryID, deviceID); err != nil {
			return err
		}
		_, err = w.queue().InsertTx(ctx, tx, CheckAckArgs{DeliveryID: job.Args.DeliveryID, Attempt: job.Args.Attempt + 1, Meta: job.Args.Meta},
			&river.InsertOpts{ScheduledAt: time.Now().Add(w.cfg.AckTimeout)})
		resent = deviceID
		return err
	})
	if err == nil && resent != "" {
		logx.Ctx(ctx).Info().Str("device_id", resent).Int("attempt", job.Args.Attempt).Msg("announcement re-sent")
		_ = w.waker.Wake(ctx, resent, job.Args.DeliveryID)
	}
	return err
}

func notify(ctx context.Context, tx pgx.Tx, deliveryID, deviceID string) error {
	_, err := tx.Exec(ctx, `select pg_notify($1, $2)`, Channel, deliveryID+" "+deviceID)
	return err
}
