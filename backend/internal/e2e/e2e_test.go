// Package e2e runs the P0 pipeline end to end against a real Postgres:
// webhook -> ingress -> worker -> push gateway -> device -> ACK.
//
// Set BARRAPOS_TEST_DATABASE_URL to a throwaway database. The test drops
// and recreates its schemas.
package e2e

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/app"
	"github.com/barraprima/barrapos/backend/internal/payments"
	"github.com/barraprima/barrapos/backend/internal/platform/config"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/migrate"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

const (
	adminToken = "test-admin"
	secret     = "test-sandbox-secret"
)

type env struct {
	otp     *captureOTP
	t       *testing.T
	ctx     context.Context
	pool    *pgxpool.Pool
	ingress *httptest.Server
	api     *httptest.Server
	push    *httptest.Server
}

func setup(t *testing.T, opts ...func(*config.Config)) *env {
	url := os.Getenv("BARRAPOS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BARRAPOS_TEST_DATABASE_URL not set")
	}
	logx.Init("e2e", "error", true)
	ctx, cancel := context.WithCancel(context.Background())

	pool, err := db.Open(ctx, url)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	// Cancel first so the push broker releases its LISTEN connection,
	// then close the pool.
	t.Cleanup(func() { cancel(); pool.Close() })
	// Drop every application schema, whatever modules exist.
	_, err = pool.Exec(ctx, `do $$ declare r record; begin
		for r in select nspname from pg_namespace
			where nspname not like 'pg\_%' and nspname not in ('information_schema', 'public') loop
			execute format('drop schema %I cascade', r.nspname);
		end loop;
		drop schema public cascade; create schema public;
		end $$;`)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.Up(ctx, pool); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		Env: "dev", DatabaseURL: url, JWTSecret: "test-jwt-secret-test-jwt-secret-00",
		AccessTTL: time.Minute, AdminToken: adminToken, SandboxSecret: secret,
		AckTimeout: 700 * time.Millisecond, MaxResends: 1, IntentTTL: 2 * time.Second,
	}
	for _, o := range opts {
		o(&cfg)
	}
	otp := &captureOTP{codes: map[string]string{}}
	a, err := app.Build(cfg, pool, true, app.Options{OTPSender: otp})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Queue.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sctx, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		_ = a.Queue.Stop(sctx)
	})
	go func() { _ = a.Gateway.Run(ctx) }()

	ei, ea, ep := httpx.New(), httpx.New(), httpx.New()
	a.RegisterIngress(ei)
	a.RegisterAPI(ea)
	a.RegisterPush(ep)
	e := &env{otp: otp, t: t, ctx: ctx, pool: pool,
		ingress: httptest.NewServer(ei), api: httptest.NewServer(ea), push: httptest.NewServer(ep)}
	t.Cleanup(e.ingress.Close)
	t.Cleanup(e.api.Close)
	t.Cleanup(e.push.Close)
	return e
}

func (e *env) ops(path string, in any) map[string]any {
	e.t.Helper()
	b, _ := json.Marshal(in)
	req, _ := http.NewRequest(http.MethodPost, e.api.URL+"/v1/ops"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	return e.do(req, http.StatusCreated)
}

// opsCall calls an ops route (our team, admin token) with any method.
func (e *env) opsCall(method, path string, in any, want int) map[string]any {
	e.t.Helper()
	b, _ := json.Marshal(in)
	if in == nil {
		b = nil
	}
	req, _ := http.NewRequest(method, e.api.URL+"/v1/ops"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+adminToken)
	return e.do(req, want)
}

func (e *env) do(req *http.Request, want int) map[string]any {
	e.t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != want {
		e.t.Fatalf("%s %s: status %d, want %d: %v", req.Method, req.URL.Path, resp.StatusCode, want, out)
	}
	return out
}

// pairDevice pairs a cashier device and returns an access token.
func (e *env) pairDevice(outletID string) (deviceID, access string) {
	e.t.Helper()
	p := e.ops("/outlets/"+outletID+"/pairing-codes", map[string]string{"mode": "cashier"})
	b, _ := json.Marshal(map[string]string{"code": p["code"].(string), "name": "HP kasir"})
	req, _ := http.NewRequest(http.MethodPost, e.api.URL+"/v1/app/pair", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	paired := e.do(req, http.StatusCreated)

	b, _ = json.Marshal(map[string]string{"refresh_token": paired["refresh_token"].(string)})
	req, _ = http.NewRequest(http.MethodPost, e.api.URL+"/v1/app/token", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	tok := e.do(req, http.StatusOK)
	return paired["device_id"].(string), tok["access_token"].(string)
}

// phone reads in a goroutine: with coder/websocket, a cancelled Read
// context closes the connection, so timeouts must not cancel reads.
type phone struct {
	t    *testing.T
	ws   *websocket.Conn
	msgs chan map[string]any
}

func (e *env) connect(access string) *phone {
	e.t.Helper()
	url := "ws" + strings.TrimPrefix(e.push.URL, "http") + "/v1/ws"
	ws, _, err := websocket.Dial(e.ctx, url, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + access}},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = ws.CloseNow() })
	p := &phone{t: e.t, ws: ws, msgs: make(chan map[string]any, 32)}
	go func() {
		for {
			_, data, err := ws.Read(e.ctx)
			if err != nil {
				close(p.msgs)
				return
			}
			var m map[string]any
			_ = json.Unmarshal(data, &m)
			p.msgs <- m
		}
	}()
	if m := p.next(2 * time.Second); m["type"] != "hello" {
		e.t.Fatalf("first message = %v, want hello", m)
	}
	return p
}

func (p *phone) next(wait time.Duration) map[string]any {
	p.t.Helper()
	select {
	case m := <-p.msgs:
		return m
	case <-time.After(wait):
		return nil
	}
}

func (p *phone) delivery(wait time.Duration) map[string]any {
	p.t.Helper()
	m := p.next(wait)
	if m == nil || m["type"] != "delivery" {
		p.t.Fatalf("expected delivery, got %v", m)
	}
	return m["delivery"].(map[string]any)
}

func (p *phone) ack(d map[string]any) {
	b, _ := json.Marshal(map[string]any{"type": "ack", "delivery_id": d["delivery_id"]})
	_ = p.ws.Write(context.Background(), websocket.MessageText, b)
}

// webhook posts a signed sandbox webhook and returns status and request ID.
func (e *env) webhook(body map[string]any, sign bool) (int, string, map[string]any) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, e.ingress.URL+"/hooks/sandbox/payment", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	sig := payments.Sandbox{Secret: secret}.Sign(b)
	if !sign {
		sig = []byte("forged")
	}
	req.Header.Set(payments.SandboxSignatureHeader, hex.EncodeToString(sig))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, resp.Header.Get(requestid.Header), out
}

func paid(eventID, txID, qr string, amount int64) map[string]any {
	return map[string]any{"event_id": eventID, "type": "payment.paid", "tx_id": txID, "qr_ref": qr,
		"amount": amount, "issuer": "DANA", "paid_at": time.Now().UTC()}
}

func (e *env) deliveryStatus(id string) string {
	var s string
	_ = e.pool.QueryRow(e.ctx, `select status from push.delivery where id = $1`, id).Scan(&s)
	return s
}

func TestStaticQRISPipeline(t *testing.T) {
	e := setup(t)

	biz := e.ops("/businesses", map[string]string{"name": "Kopi Senja"})
	bid := biz["id"].(string)
	tebet := e.ops("/businesses/"+bid+"/outlets", map[string]string{"name": "Tebet", "business_day_cutoff": "04:00"})["id"].(string)
	kemang := e.ops("/businesses/"+bid+"/outlets", map[string]string{"name": "Kemang", "time_zone": "Asia/Jakarta"})["id"].(string)
	e.ops("/businesses/"+bid+"/static-qrs", map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-TEBET", "scope": "outlet", "outlet_id": tebet})
	e.ops("/businesses/"+bid+"/static-qrs", map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-BIZ", "scope": "business", "announce_outlet_ids": []string{tebet, kemang}})

	_, tebetAccess := e.pairDevice(tebet)
	_, kemangAccess := e.pairDevice(kemang)
	tebetPhone := e.connect(tebetAccess)

	t.Run("outlet QR is announced at that outlet with the webhook's request id", func(t *testing.T) {
		start := time.Now()
		status, reqID, out := e.webhook(paid("evt-1", "tx-1", "QR-TEBET", 25000), true)
		if status != http.StatusOK || out["status"] != "accepted" {
			t.Fatalf("webhook: %d %v", status, out)
		}
		d := tebetPhone.delivery(5 * time.Second)
		if d["amount"].(float64) != 25000 || d["method"] != "qris_static" || d["outlet_id"] != tebet {
			t.Fatalf("unexpected delivery %v", d)
		}
		if d["request_id"] != reqID || reqID == "" {
			t.Fatalf("request id not propagated: delivery %v, webhook %q", d["request_id"], reqID)
		}
		tebetPhone.ack(d)
		waitFor(t, func() bool { return e.deliveryStatus(d["delivery_id"].(string)) == "acked" })
		t.Logf("webhook to ack: %s", time.Since(start))
	})

	t.Run("duplicate event is ignored", func(t *testing.T) {
		_, _, out := e.webhook(paid("evt-1", "tx-1", "QR-TEBET", 25000), true)
		if out["status"] != "duplicate" {
			t.Fatalf("got %v, want duplicate", out)
		}
	})

	t.Run("same transaction under a new event id is not announced twice", func(t *testing.T) {
		_, _, out := e.webhook(paid("evt-1b", "tx-1", "QR-TEBET", 25000), true)
		if out["status"] != "accepted" {
			t.Fatalf("got %v", out)
		}
		if m := tebetPhone.next(1500 * time.Millisecond); m != nil {
			t.Fatalf("unexpected second announcement: %v", m)
		}
		var n int
		_ = e.pool.QueryRow(e.ctx, `select count(*) from payments.payment where provider_tx_id = 'tx-1'`).Scan(&n)
		if n != 1 {
			t.Fatalf("payments for tx-1 = %d, want 1", n)
		}
	})

	t.Run("business QR has no outlet and reaches every announce outlet, including late connections", func(t *testing.T) {
		e.webhook(paid("evt-2", "tx-2", "QR-BIZ", 18000), true)
		d := tebetPhone.delivery(5 * time.Second)
		if _, has := d["outlet_id"]; has {
			t.Fatalf("business QR delivery should carry no outlet: %v", d)
		}
		tebetPhone.ack(d)

		var outlet *string
		_ = e.pool.QueryRow(e.ctx, `select outlet_id from payments.payment where provider_tx_id = 'tx-2'`).Scan(&outlet)
		if outlet != nil {
			t.Fatalf("business QR payment has outlet %q", *outlet)
		}

		kemangPhone := e.connect(kemangAccess) // connects after the payment: catch-up
		k := kemangPhone.delivery(3 * time.Second)
		if k["payment_id"] != d["payment_id"] {
			t.Fatalf("kemang got %v, want payment %v", k["payment_id"], d["payment_id"])
		}
		kemangPhone.ack(k)
	})

	t.Run("unacknowledged delivery is re-sent, then marked failed", func(t *testing.T) {
		e.webhook(paid("evt-3", "tx-3", "QR-TEBET", 5000), true)
		first := tebetPhone.delivery(5 * time.Second)
		again := tebetPhone.delivery(5 * time.Second) // resend after the ack timeout
		if again["delivery_id"] != first["delivery_id"] {
			t.Fatalf("resend has different delivery id")
		}
		waitFor(t, func() bool { return e.deliveryStatus(first["delivery_id"].(string)) == "failed" })
	})

	t.Run("forged signature is rejected", func(t *testing.T) {
		status, _, _ := e.webhook(paid("evt-4", "tx-4", "QR-TEBET", 1000), false)
		if status != http.StatusUnauthorized {
			t.Fatalf("status %d, want 401", status)
		}
	})

	t.Run("unknown QR is kept with an error, never dropped", func(t *testing.T) {
		e.webhook(paid("evt-5", "tx-5", "QR-NOPE", 1000), true)
		waitFor(t, func() bool {
			var errText *string
			_ = e.pool.QueryRow(e.ctx, `select error from payments.webhook_event where provider_event_id = 'evt-5'`).Scan(&errText)
			return errText != nil && *errText == "unknown_qr_ref"
		})
	})

	t.Run("business QR cannot announce at an own-account outlet", func(t *testing.T) {
		mitra := e.ops("/businesses/"+bid+"/outlets", map[string]string{"name": "Bandung", "settlement_mode": "own_account"})["id"].(string)
		b, _ := json.Marshal(map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-BIZ-2", "scope": "business", "announce_outlet_ids": []string{mitra}})
		req, _ := http.NewRequest(http.MethodPost, e.api.URL+"/v1/ops/businesses/"+bid+"/static-qrs", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+adminToken)
		e.do(req, http.StatusBadRequest)
	})
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("condition not met in time")
}
