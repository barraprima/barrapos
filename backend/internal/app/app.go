// Package app wires modules together for each process role. Modules never
// import each other; the small adapters below connect them.
package app

import (
	"context"
	"crypto/subtle"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/riverqueue/river"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/device"
	"github.com/barraprima/barrapos/backend/internal/identity"
	"github.com/barraprima/barrapos/backend/internal/payments"
	"github.com/barraprima/barrapos/backend/internal/platform/config"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/queue"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
	"github.com/barraprima/barrapos/backend/internal/push"
	"github.com/barraprima/barrapos/backend/internal/tenant"
)

// App holds the modules of one process.
type App struct {
	Cfg       config.Config
	Pool      *pgxpool.Pool
	Queue     *queue.Client
	Tenant    *tenant.Service
	Identity  *identity.Service
	Devices   *device.Service
	Providers payments.Registry
	StaticQRs *payments.StaticQRs
	Ingress   *payments.Ingress
	Gateway   *push.Gateway
}

// Options replace defaults, mainly for tests.
type Options struct {
	OTPSender identity.OTPSender
}

// Build creates every module. runJobs is true only for the worker role.
func Build(cfg config.Config, pool *pgxpool.Pool, runJobs bool, opts Options) (*App, error) {
	if opts.OTPSender == nil {
		opts.OTPSender = identity.LogSender{}
	}
	a := &App{Cfg: cfg, Pool: pool}
	// tenant publishes BusinessCreated; identity makes the creator owner.
	a.Tenant = tenant.NewService(pool, func(ctx context.Context, tx pgx.Tx, e contracts.BusinessCreated) error {
		return a.Identity.OnBusinessCreated(ctx, tx, e)
	})
	a.Identity = identity.NewService(pool, opts.OTPSender, a.Tenant, cfg.JWTSecret)
	outlets := outletAdapter{a.Tenant}
	a.Devices = device.NewService(pool, outlets, cfg.JWTSecret, cfg.AccessTTL)
	a.Providers = payments.NewRegistry(payments.Sandbox{Secret: cfg.SandboxSecret})
	a.StaticQRs = payments.NewStaticQRs(pool, outlets)

	settings := push.Settings{AckTimeout: cfg.AckTimeout, MaxResends: cfg.MaxResends}
	getQueue := func() *queue.Client { return a.Queue }
	waker := push.LogWaker{}

	workers := river.NewWorkers()
	// payments publishes PaymentConfirmed; push subscribes (announcement).
	onPaid := func(ctx context.Context, tx pgx.Tx, e contracts.PaymentConfirmed) error {
		return push.OnPaymentConfirmed(a.Queue)(ctx, tx, e)
	}
	river.AddWorker(workers, payments.NewProcessWebhookWorker(pool, a.Providers, onPaid))
	river.AddWorker(workers, push.NewAnnounceWorker(pool, getQueue, deviceAdapter{a.Devices}, waker, settings))
	river.AddWorker(workers, push.NewCheckAckWorker(pool, getQueue, waker, settings))

	q, err := queue.New(pool, workers, runJobs, 20)
	if err != nil {
		return nil, err
	}
	a.Queue = q
	a.Ingress = payments.NewIngress(pool, q, a.Providers)
	a.Gateway = push.NewGateway(pool, deviceAdapter{a.Devices}, a.Devices, push.NewPGBroker(pool))
	return a, nil
}

// RegisterIngress adds webhook routes.
func (a *App) RegisterIngress(e *echo.Echo) {
	a.health(e, "ingress")
	a.Ingress.Register(e)
}

// RegisterAPI adds app, portal and ops routes.
func (a *App) RegisterAPI(e *echo.Echo) {
	a.health(e, "api")
	if len(a.Cfg.CORSOrigins) > 0 {
		e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
			AllowOrigins:     a.Cfg.CORSOrigins,
			AllowCredentials: true,
			AllowHeaders:     []string{"Content-Type", "Authorization", requestid.Header},
			ExposeHeaders:    []string{requestid.Header},
		}))
	}
	a.Devices.RegisterApp(e.Group("/v1/app"))

	a.Identity.RegisterAuth(e.Group("/v1/auth"), identity.CookieSettings{Domain: a.Cfg.CookieDomain, Secure: a.Cfg.Env != "dev"})
	portal := e.Group("/v1/portal", a.Identity.SessionMiddleware)
	a.Identity.RegisterPortal(portal)
	a.Tenant.RegisterPortal(portal)
	biz := portal.Group("/businesses/:business_id", a.Identity.ScopeMiddleware)
	a.Tenant.RegisterBusiness(biz)
	a.Identity.RegisterBusiness(biz, a.Tenant)
	a.Devices.RegisterBusiness(biz)
	a.StaticQRs.RegisterBusiness(biz)

	ops := e.Group("/v1/ops", a.opsAuth)
	a.Tenant.RegisterOps(ops)
	a.Devices.RegisterOps(ops)
	a.StaticQRs.RegisterOps(ops)
}

// RegisterPush adds the device WebSocket.
func (a *App) RegisterPush(e *echo.Echo) {
	a.health(e, "push")
	a.Gateway.Register(e)
}

// RegisterWorker adds only a health check.
func (a *App) RegisterWorker(e *echo.Echo) { a.health(e, "worker") }

func (a *App) health(e *echo.Echo, role string) {
	e.GET("/healthz", func(c echo.Context) error {
		if err := a.Pool.Ping(c.Request().Context()); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "db_down", "role": role})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ok", "role": role})
	})
}

// opsAuth is a stand-in for internal staff login: a shared admin token.
func (a *App) opsAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if a.Cfg.AdminToken == "" {
			return httpx.NewError(http.StatusServiceUnavailable, "ops_disabled", "BARRAPOS_ADMIN_TOKEN is not set")
		}
		got := device.BearerToken(c.Request())
		if subtle.ConstantTimeCompare([]byte(got), []byte(a.Cfg.AdminToken)) != 1 {
			return httpx.ErrUnauthorized
		}
		return next(c)
	}
}

// --- adapters between modules ---

type outletAdapter struct{ t *tenant.Service }

func (o outletAdapter) LookupOutlet(ctx context.Context, id string) (device.Outlet, error) {
	out, err := o.t.GetOutlet(ctx, id)
	return device.Outlet{ID: out.ID, BusinessID: out.BusinessID}, err
}

func (o outletAdapter) LookupPaymentOutlet(ctx context.Context, id string) (payments.Outlet, error) {
	out, err := o.t.GetOutlet(ctx, id)
	return payments.Outlet{ID: out.ID, BusinessID: out.BusinessID, SettlementMode: out.SettlementMode}, err
}

type deviceAdapter struct{ d *device.Service }

func (d deviceAdapter) AnnounceTargets(ctx context.Context, outletIDs []string) ([]push.Target, error) {
	devs, err := d.d.AnnounceDevices(ctx, outletIDs)
	out := make([]push.Target, 0, len(devs))
	for _, x := range devs {
		out = append(out, push.Target{DeviceID: x.ID, BusinessID: x.BusinessID, OutletID: x.OutletID})
	}
	return out, err
}

func (d deviceAdapter) AuthenticateDevice(ctx context.Context, token string) (push.Identity, error) {
	x, err := d.d.Authenticate(ctx, token)
	return push.Identity{DeviceID: x.ID, BusinessID: x.BusinessID, OutletID: x.OutletID}, err
}

var _ push.HealthSink = (*device.Service)(nil)
