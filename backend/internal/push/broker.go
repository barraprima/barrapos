package push

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/platform/logx"
)

// Notice says a delivery is ready for a device.
type Notice struct {
	DeliveryID string
	DeviceID   string
}

// Broker carries notices to every push gateway. Postgres LISTEN/NOTIFY
// reaches all gateway processes, so several push servers already work;
// swap in Redis or NATS pub/sub when Postgres becomes the bottleneck.
type Broker interface {
	// Run blocks until ctx ends. onConnect runs after every (re)connect,
	// so the gateway can re-send anything published while disconnected.
	Run(ctx context.Context, onNotice func(Notice), onConnect func()) error
}

type PGBroker struct{ pool *pgxpool.Pool }

func NewPGBroker(pool *pgxpool.Pool) *PGBroker { return &PGBroker{pool: pool} }

func (b *PGBroker) Run(ctx context.Context, onNotice func(Notice), onConnect func()) error {
	backoff := time.Second
	for ctx.Err() == nil {
		err := b.listen(ctx, onNotice, onConnect)
		if ctx.Err() != nil {
			return nil
		}
		logx.Ctx(ctx).Error().Err(err).Dur("retry_in", backoff).Msg("push broker disconnected")
		select {
		case <-ctx.Done():
		case <-time.After(backoff):
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
	return nil
}

func (b *PGBroker) listen(ctx context.Context, onNotice func(Notice), onConnect func()) error {
	conn, err := b.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "listen "+Channel); err != nil {
		return err
	}
	logx.Ctx(ctx).Info().Msg("push broker listening")
	onConnect()
	for {
		n, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}
		deliveryID, deviceID, ok := strings.Cut(n.Payload, " ")
		if !ok {
			continue
		}
		onNotice(Notice{DeliveryID: deliveryID, DeviceID: deviceID})
	}
}
