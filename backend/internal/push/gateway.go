package push

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

const (
	pingEvery   = 25 * time.Second
	writeWait   = 10 * time.Second
	sendBuffer  = 64
	catchUpSpan = "24 hours"
)

// Identity is an authenticated device.
type Identity struct {
	DeviceID   string
	BusinessID string
	OutletID   string
}

// Authenticator is implemented by the device module.
type Authenticator interface {
	AuthenticateDevice(ctx context.Context, token string) (Identity, error)
}

// HealthSink stores device health and presence (device module).
type HealthSink interface {
	RecordHealth(ctx context.Context, deviceID string, report json.RawMessage) error
	Seen(ctx context.Context, deviceID string) error
}

// Gateway keeps one WebSocket per device and writes deliveries to it.
type Gateway struct {
	pool   *pgxpool.Pool
	auth   Authenticator
	health HealthSink
	broker Broker

	mu    sync.Mutex
	conns map[string]*client
}

type client struct {
	id    Identity
	ctx   context.Context
	send  chan []byte
	close context.CancelFunc
}

func NewGateway(pool *pgxpool.Pool, auth Authenticator, health HealthSink, broker Broker) *Gateway {
	return &Gateway{pool: pool, auth: auth, health: health, broker: broker, conns: map[string]*client{}}
}

func (g *Gateway) Register(e *echo.Echo) {
	e.GET("/v1/ws", g.serve)
}

// Run consumes broker notices until ctx ends.
func (g *Gateway) Run(ctx context.Context) error {
	return g.broker.Run(ctx,
		func(n Notice) {
			if c := g.get(n.DeviceID); c != nil {
				g.deliver(c, n.DeliveryID)
			}
		},
		func() {
			for _, c := range g.all() {
				g.catchUp(c)
			}
		})
}

// Connected returns how many devices are connected to this process.
func (g *Gateway) Connected() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.conns)
}

func (g *Gateway) serve(c echo.Context) error {
	r := c.Request()
	token := bearer(r)
	if token == "" {
		token = r.URL.Query().Get("access_token")
	}
	id, err := g.auth.AuthenticateDevice(r.Context(), token)
	if err != nil {
		return httpx.ErrUnauthorized
	}
	ws, err := websocket.Accept(c.Response(), r, nil)
	if err != nil {
		return nil // Accept already wrote the HTTP error
	}
	ws.SetReadLimit(64 << 10)

	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	ctx = logx.With(ctx, map[string]string{"device_id": id.DeviceID, "business_id": id.BusinessID, "outlet_id": id.OutletID})
	cl := &client{id: id, ctx: ctx, send: make(chan []byte, sendBuffer), close: cancel}
	g.add(cl)
	logx.Ctx(ctx).Info().Msg("device connected")
	_ = g.health.Seen(ctx, id.DeviceID)

	defer func() {
		cancel()
		g.remove(cl)
		_ = g.health.Seen(context.WithoutCancel(ctx), id.DeviceID)
		_ = ws.CloseNow()
		logx.Ctx(ctx).Info().Msg("device disconnected")
	}()

	hello, _ := json.Marshal(map[string]any{"type": "hello", "device_id": id.DeviceID, "server_time": time.Now().UTC()})
	cl.send <- hello
	g.catchUp(cl)

	go g.writeLoop(ctx, cancel, ws, cl)
	g.readLoop(ctx, ws, cl)
	return nil
}

func (g *Gateway) writeLoop(ctx context.Context, cancel context.CancelFunc, ws *websocket.Conn, cl *client) {
	defer cancel()
	ticker := time.NewTicker(pingEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case msg := <-cl.send:
			wctx, wcancel := context.WithTimeout(ctx, writeWait)
			err := ws.Write(wctx, websocket.MessageText, msg)
			wcancel()
			if err != nil {
				return
			}
		case <-ticker.C:
			pctx, pcancel := context.WithTimeout(ctx, writeWait)
			err := ws.Ping(pctx)
			pcancel()
			if err != nil {
				return
			}
		}
	}
}

type inbound struct {
	Type       string          `json:"type"`
	DeliveryID string          `json:"delivery_id"`
	Report     json.RawMessage `json:"report"`
}

func (g *Gateway) readLoop(ctx context.Context, ws *websocket.Conn, cl *client) {
	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var m inbound
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		switch m.Type {
		case "ack":
			g.ack(cl, m.DeliveryID)
		case "health":
			if err := g.health.RecordHealth(ctx, cl.id.DeviceID, m.Report); err != nil {
				logx.Ctx(ctx).Error().Err(err).Msg("record health failed")
			}
		}
	}
}

// deliver writes one delivery to a connected device and marks it sent.
func (g *Gateway) deliver(cl *client, deliveryID string) {
	ctx := cl.ctx
	var (
		payload []byte
		status  string
		reqID   string
	)
	err := g.pool.QueryRow(ctx, `select payload, status, request_id from push.delivery where id = $1 and device_id = $2`,
		deliveryID, cl.id.DeviceID).Scan(&payload, &status, &reqID)
	if err != nil {
		if !db.IsNoRows(err) && !errors.Is(err, context.Canceled) {
			logx.Ctx(ctx).Error().Err(err).Str("delivery_id", deliveryID).Msg("load delivery failed")
		}
		return
	}
	if status == "acked" || status == "failed" {
		return
	}
	msg, _ := json.Marshal(map[string]any{"type": "delivery", "delivery": json.RawMessage(payload)})
	select {
	case cl.send <- msg:
	default:
		logx.Ctx(ctx).Warn().Str("delivery_id", deliveryID).Msg("device send buffer full; will be re-sent")
		return
	}
	_, _ = g.pool.Exec(ctx, `update push.delivery set status = 'sent', sent_at = coalesce(sent_at, now()) where id = $1 and status = 'pending'`, deliveryID)
	dctx := logx.WithRequest(requestid.With(ctx, reqID))
	logx.Ctx(dctx).Info().Str("device_id", cl.id.DeviceID).Str("delivery_id", deliveryID).Msg("delivery sent")
}

// catchUp re-sends everything still open for this device, for example
// after a reconnect.
func (g *Gateway) catchUp(cl *client) {
	rows, err := g.pool.Query(cl.ctx, `
		select id from push.delivery
		where device_id = $1 and status in ('pending', 'sent') and created_at > now() - $2::interval
		order by created_at`, cl.id.DeviceID, catchUpSpan)
	if err != nil {
		return
	}
	var pending []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			pending = append(pending, id)
		}
	}
	rows.Close()
	for _, id := range pending {
		g.deliver(cl, id)
	}
}

func (g *Gateway) ack(cl *client, deliveryID string) {
	var (
		reqID   string
		latency float64
	)
	err := g.pool.QueryRow(cl.ctx, `
		update push.delivery set status = 'acked', acked_at = now()
		where id = $1 and device_id = $2 and status <> 'acked'
		returning request_id, extract(epoch from (now() - created_at)) * 1000`, deliveryID, cl.id.DeviceID).Scan(&reqID, &latency)
	if err != nil {
		return // unknown, foreign or already acked
	}
	ctx := logx.WithRequest(requestid.With(cl.ctx, reqID))
	logx.Ctx(ctx).Info().Str("device_id", cl.id.DeviceID).Str("delivery_id", deliveryID).
		Float64("ack_latency_ms", latency).Msg("delivery acknowledged")
}

func (g *Gateway) add(c *client) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if old, ok := g.conns[c.id.DeviceID]; ok {
		old.close() // one live connection per device
	}
	g.conns[c.id.DeviceID] = c
}

func (g *Gateway) remove(c *client) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.conns[c.id.DeviceID] == c {
		delete(g.conns, c.id.DeviceID)
	}
}

func (g *Gateway) get(deviceID string) *client {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.conns[deviceID]
}

func (g *Gateway) all() []*client {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]*client, 0, len(g.conns))
	for _, c := range g.conns {
		out = append(out, c)
	}
	return out
}

func bearer(r *http.Request) string {
	const p = "Bearer "
	if h := r.Header.Get("Authorization"); len(h) > len(p) && h[:len(p)] == p {
		return h[len(p):]
	}
	return ""
}
