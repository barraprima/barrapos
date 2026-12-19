// Command barrapos is the single backend binary. The first argument picks
// the role; each role runs as its own process in production:
//
//	barrapos migrate   apply database migrations (run before deploy)
//	barrapos ingress   aggregator webhooks            (default :8081)
//	barrapos api       REST for app, portal and ops   (default :8080)
//	barrapos push      device WebSocket gateway       (default :8082)
//	barrapos worker    background jobs                (health on :8083)
//	barrapos all       every role in one process (local development)
//	barrapos healthcheck URL   exit 0 if URL answers 2xx (Docker HEALTHCHECK;
//	                           the distroless image has no curl)
//
// Dev tools:
//
//	barrapos dev-webhook -url http://localhost:8081 -qr QR-TEBET -amount 25000
//	barrapos dev-device  -api http://localhost:8080 -push ws://localhost:8082 -refresh drt_...
package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/labstack/echo/v4"
	"golang.org/x/sync/errgroup"

	"github.com/barraprima/barrapos/backend/internal/app"
	"github.com/barraprima/barrapos/backend/internal/payments"
	"github.com/barraprima/barrapos/backend/internal/platform/config"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/migrate"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

var defaultAddr = map[string]string{"api": ":8080", "ingress": ":8081", "push": ":8082", "worker": ":8083"}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: barrapos <migrate|ingress|api|push|worker|all|dev-webhook|dev-device>")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	role := os.Args[1]
	var err error
	switch role {
	case "dev-webhook":
		err = devWebhook(ctx, os.Args[2:])
	case "dev-device":
		err = devDevice(ctx, os.Args[2:])
	case "healthcheck":
		err = healthcheck(os.Args[2:])
	default:
		err = run(ctx, role)
	}
	if err != nil {
		logx.Base().Error().Err(err).Msg("exit")
		os.Exit(1)
	}
}

func run(ctx context.Context, role string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logx.Init(role, cfg.LogLevel, cfg.LogPretty)
	ctx = logx.Base().WithContext(ctx)

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if role == "migrate" {
		return migrate.Up(ctx, pool)
	}

	roles := []string{role}
	if role == "all" {
		roles = []string{"ingress", "api", "push", "worker"}
	} else if _, ok := defaultAddr[role]; !ok {
		return fmt.Errorf("unknown role %q", role)
	}

	runJobs := role == "worker" || role == "all"
	a, err := app.Build(cfg, pool, runJobs, app.Options{})
	if err != nil {
		return err
	}

	g, ctx := errgroup.WithContext(ctx)
	for _, r := range roles {
		e := httpx.New()
		switch r {
		case "ingress":
			a.RegisterIngress(e)
		case "api":
			a.RegisterAPI(e)
		case "push":
			a.RegisterPush(e)
			g.Go(func() error { return a.Gateway.Run(ctx) })
		case "worker":
			a.RegisterWorker(e)
		}
		addr := defaultAddr[r]
		if cfg.HTTPAddr != "" && role != "all" {
			addr = cfg.HTTPAddr
		}
		g.Go(func() error { return serve(ctx, e, addr, r) })
	}
	if runJobs {
		if err := a.Queue.Start(ctx); err != nil {
			return err
		}
		g.Go(func() error {
			<-ctx.Done()
			sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return a.Queue.Stop(sctx)
		})
	}
	return g.Wait()
}

func serve(ctx context.Context, e *echo.Echo, addr, role string) error {
	errc := make(chan error, 1)
	go func() { errc <- e.Start(addr) }()
	logx.Base().Info().Str("role", role).Str("addr", addr).Msg("listening")
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return e.Shutdown(sctx)
	}
}

// devWebhook sends a signed sandbox payment webhook, like the aggregator
// would. The canary check uses the same path.
func devWebhook(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dev-webhook", flag.ExitOnError)
	url := fs.String("url", "http://localhost:8081", "ingress base URL")
	qr := fs.String("qr", "", "static QR reference")
	amount := fs.Int64("amount", 25000, "amount in rupiah")
	issuer := fs.String("issuer", "DANA", "issuer name")
	secret := fs.String("secret", os.Getenv("BARRAPOS_SANDBOX_SECRET"), "sandbox secret")
	_ = fs.Parse(args)
	if *qr == "" {
		return errors.New("-qr is required")
	}
	body, _ := json.Marshal(map[string]any{
		"event_id": ids.New("evt"), "type": payments.KindPaymentPaid, "tx_id": ids.New("tx"),
		"qr_ref": *qr, "amount": *amount, "issuer": *issuer, "paid_at": time.Now().UTC(),
	})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, *url+"/hooks/sandbox/payment", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(payments.SandboxSignatureHeader, hex.EncodeToString(payments.Sandbox{Secret: *secret}.Sign(body)))
	req.Header.Set(requestid.Header, requestid.New())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	fmt.Printf("%d %s request_id=%s\n", resp.StatusCode, bytes.TrimSpace(out), resp.Header.Get(requestid.Header))
	return nil
}

// devDevice acts as a cashier phone: it connects, prints and ACKs.
func devDevice(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("dev-device", flag.ExitOnError)
	api := fs.String("api", "http://localhost:8080", "api base URL")
	pushURL := fs.String("push", "ws://localhost:8082", "push base URL")
	refresh := fs.String("refresh", "", "device refresh token")
	_ = fs.Parse(args)

	body, _ := json.Marshal(map[string]string{"refresh_token": *refresh})
	resp, err := http.Post(*api+"/v1/app/token", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&tok)
	resp.Body.Close()
	if tok.AccessToken == "" {
		return fmt.Errorf("token refresh failed: %s", resp.Status)
	}

	ws, _, err := websocket.Dial(ctx, *pushURL+"/v1/ws", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + tok.AccessToken}},
	})
	if err != nil {
		return err
	}
	defer ws.CloseNow()
	fmt.Println("connected; waiting for payments (Ctrl+C to stop)")
	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			return nil
		}
		var m struct {
			Type     string `json:"type"`
			Delivery struct {
				DeliveryID string `json:"delivery_id"`
				Amount     int64  `json:"amount"`
				Method     string `json:"method"`
				Issuer     string `json:"issuer"`
			} `json:"delivery"`
		}
		_ = json.Unmarshal(data, &m)
		fmt.Println(string(data))
		if m.Type == "delivery" {
			fmt.Printf(">> Pembayaran diterima, Rp %d (%s %s)\n", m.Delivery.Amount, m.Delivery.Method, m.Delivery.Issuer)
			ack, _ := json.Marshal(map[string]string{"type": "ack", "delivery_id": m.Delivery.DeliveryID})
			_ = ws.Write(ctx, websocket.MessageText, ack)
		}
	}
}

func healthcheck(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: barrapos healthcheck URL")
	}
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get(args[0])
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("health: status %d", resp.StatusCode)
	}
	return nil
}
