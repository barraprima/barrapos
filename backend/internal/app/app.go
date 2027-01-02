// Package app wires modules together for each process role. Modules never
// import each other; the small adapters below connect them.
package app

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/riverqueue/river"

	"github.com/barraprima/barrapos/backend/internal/catalog"
	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/device"
	"github.com/barraprima/barrapos/backend/internal/identity"
	"github.com/barraprima/barrapos/backend/internal/ledger"
	"github.com/barraprima/barrapos/backend/internal/orders"
	"github.com/barraprima/barrapos/backend/internal/payments"
	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/config"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/queue"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
	"github.com/barraprima/barrapos/backend/internal/platform/secretbox"
	"github.com/barraprima/barrapos/backend/internal/push"
	"github.com/barraprima/barrapos/backend/internal/staff"
	"github.com/barraprima/barrapos/backend/internal/tenant"
)

// App holds the modules of one process.
type App struct {
	Cfg       config.Config
	Pool      *pgxpool.Pool
	Queue     *queue.Client
	Tenant    *tenant.Service
	Identity  *identity.Service
	Staff     *staff.Service
	Catalog   *catalog.Service
	Orders    *orders.Service
	Ledger    *ledger.Service
	Devices   *device.Service
	Providers payments.Registry
	Accounts  *payments.Accounts
	StaticQRs *payments.StaticQRs
	Ingress   *payments.Ingress
	Intents   *payments.Intents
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
	key := cfg.SecretsKey
	if key == nil {
		key = secretbox.DevKey() // config refuses this outside dev
	}
	box, err := secretbox.New(key)
	if err != nil {
		return nil, err
	}
	doku := payments.NewDOKU()
	a.Providers = payments.NewRegistry(
		payments.Sandbox{Secret: cfg.SandboxSecret},
		doku,
		payments.Midtrans{BaseURL: cfg.MidtransBaseURL, HookBaseURL: cfg.HookBaseURL, Acquirer: cfg.MidtransAcquirer},
	)
	a.Accounts = payments.NewAccounts(pool, box, a.Providers, outlets)
	a.StaticQRs = payments.NewStaticQRs(pool, outlets)

	settings := push.Settings{AckTimeout: cfg.AckTimeout, MaxResends: cfg.MaxResends}
	getQueue := func() *queue.Client { return a.Queue }
	waker := push.LogWaker{}

	workers := river.NewWorkers()
	a.Staff = staff.NewService(pool)
	a.Catalog = catalog.NewService(pool, outlets)
	a.Ledger = ledger.NewService(pool, a.Tenant, a.Staff, a.Accounts)
	a.Staff.SetCashTotals(a.Ledger)
	a.Staff.SetLoginDeps(deviceRegistrar{a.Devices}, accountsAdapter{a.Identity}, outletAdapter{a.Tenant})
	// identity publishes AccessChanged; staff ends that person's POS sessions.
	a.Identity.SetOnAccessChanged(a.Staff.OnAccessChanged)
	// device publishes DeviceRetired; staff closes that device's open shift.
	a.Devices.SetOnRetired(a.Staff.OnDeviceRetired)

	// payments publishes PaymentConfirmed; subscribers, in the same
	// transaction: ledger records it, push queues the announcement.
	onPaid := func(ctx context.Context, tx pgx.Tx, e contracts.PaymentConfirmed) error {
		if err := a.Ledger.OnPaymentConfirmed(ctx, tx, e); err != nil {
			return err
		}
		if err := a.Orders.OnPaymentConfirmed(ctx, tx, e); err != nil {
			return err
		}
		return push.OnPaymentConfirmed(a.Queue)(ctx, tx, e)
	}
	river.AddWorker(workers, payments.NewProcessWebhookWorker(pool, a.Providers, onPaid))
	river.AddWorker(workers, payments.NewExpireIntentsWorker(pool))
	river.AddWorker(workers, payments.NewQueryDOKUWorker(pool, a.Accounts, doku, getQueue))
	river.AddWorker(workers, payments.NewCancelProviderQRWorker(pool, a.Providers, a.Accounts))
	river.AddWorker(workers, push.NewAnnounceWorker(pool, getQueue, deviceAdapter{a.Devices}, waker, settings))
	river.AddWorker(workers, push.NewCheckAckWorker(pool, getQueue, waker, settings))

	var q *queue.Client
	q, err = queue.New(pool, workers, runJobs, 20, []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(time.Minute),
			func() (river.JobArgs, *river.InsertOpts) { return payments.ExpireIntentsArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
	})
	if err != nil {
		return nil, err
	}
	a.Queue = q
	a.Ingress = payments.NewIngress(pool, q, a.Providers, a.Accounts)
	// Without a connected payment account there is no dynamic QRIS
	// (staging and production alike): the app says QRIS is being set up.
	// Only local development falls back to the fake sandbox provider.
	fallback := ""
	if cfg.Env == "dev" {
		fallback = "sandbox"
	}
	a.Intents = payments.NewIntents(pool, a.Providers, a.Accounts, getQueue, fallback, a.Staff, cfg.IntentTTL)
	a.Orders = orders.NewService(pool, menuAdapter{a.Catalog}, outletAdapter{a.Tenant}, intentAdapter{a.Intents}, cashAdapter{a.Ledger})
	a.Staff.SetOpenBills(a.Orders)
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
			AllowOriginFunc:  func(origin string) (bool, error) { return originAllowed(a.Cfg.CORSOrigins, origin), nil },
			AllowCredentials: true,
			AllowHeaders:     []string{"Content-Type", "Authorization", requestid.Header},
			ExposeHeaders:    []string{requestid.Header},
		}))
	}
	a.Orders.RegisterScan(e.Group("/v1/scan", middleware.BodyLimit("32K"), middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(15))))
	app := e.Group("/v1/app")
	a.Devices.RegisterApp(app)  // pair, token: no device auth yet
	a.Staff.RegisterPublic(app) // cashier email + password login
	dev := app.Group("", a.deviceAuth, kitchenGuard)
	dev.GET("/me", a.deviceMe)
	a.Staff.RegisterDevice(dev)
	a.Ledger.RegisterDevice(dev)
	a.Intents.RegisterDevice(dev)
	a.Catalog.RegisterDevice(dev)
	a.Orders.RegisterDevice(dev)
	cashier := dev.Group("", a.Staff.CashierMiddleware)
	a.Staff.RegisterCashier(cashier)
	a.Ledger.RegisterCashier(cashier)
	a.Intents.RegisterCashier(cashier)
	a.Catalog.RegisterCashier(cashier)
	a.Orders.RegisterCashier(cashier)
	cashier.POST("/kitchen/pairing-codes", a.kitchenPairing)
	// Owners and managers manage products and tables from the app with the
	// same rules as the portal: their membership scope, not the device.
	manage := cashier.Group("/manage", a.posScope)
	a.Catalog.RegisterBusiness(manage)
	a.Orders.RegisterBusiness(manage)

	a.Identity.RegisterAuth(e.Group("/v1/auth"), identity.CookieSettings{Domain: a.Cfg.CookieDomain, Secure: a.Cfg.Env != "dev"})
	portal := e.Group("/v1/portal", a.Identity.SessionMiddleware)
	a.Identity.RegisterPortal(portal)
	a.Tenant.RegisterPortal(portal)
	biz := portal.Group("/businesses/:business_id", a.Identity.ScopeMiddleware)
	a.Tenant.RegisterBusiness(biz)
	a.Identity.RegisterBusiness(biz, a.Tenant)
	a.Devices.RegisterBusiness(biz)
	a.Intents.RegisterStatus(biz, a.StaticQRs)
	a.Staff.RegisterBusiness(biz)
	a.Ledger.RegisterBusiness(biz)
	a.Catalog.RegisterBusiness(biz)
	a.Orders.RegisterBusiness(biz)
	biz.PUT("/outlets/:outlet_id/tables/:table_id/scan", a.Orders.SetScan)

	ops := e.Group("/v1/ops", a.opsAuth)
	a.Tenant.RegisterOps(ops)
	a.Devices.RegisterOps(ops)
	a.StaticQRs.RegisterOps(ops)
	a.Accounts.RegisterOps(ops)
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

// originAllowed matches an Origin against the configured list. An entry
// ending in ":*" allows any port on that host (local portal development:
// "http://localhost:*").
func originAllowed(allowed []string, origin string) bool {
	for _, a := range allowed {
		host, wildcard := strings.CutSuffix(a, ":*")
		if !wildcard && a == origin {
			return true
		}
		if wildcard {
			if port, ok := strings.CutPrefix(origin, host+":"); ok && port != "" && strings.Trim(port, "0123456789") == "" {
				return true
			}
		}
	}
	return false
}

// kitchenGuard keeps a kitchen screen to its own routes: it shows tickets
// and the menu, and never signs people in or touches money.
func kitchenGuard(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		dev, ok := access.DeviceFrom(c.Request().Context())
		if !ok || dev.Mode != "kitchen" {
			return next(c)
		}
		p := c.Path()
		if p == "/v1/app/me" || p == "/v1/app/menu" || strings.HasPrefix(p, "/v1/app/kitchen/tickets") {
			return next(c)
		}
		return httpx.NewError(http.StatusForbidden, "kitchen_device", "this is a kitchen screen")
	}
}

// posScope gives a signed-in owner or manager on the POS their portal
// scope for this business. Cashiers get 403 (they cannot manage).
func (a *App) posScope(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		dev, _ := access.DeviceFrom(ctx)
		cashier, ok := access.CashierFrom(ctx)
		if !ok || cashier.UserID == "" || !cashier.Manages() {
			return httpx.NewError(http.StatusForbidden, "managers_only", "only owners and managers can change this")
		}
		sc, err := a.Identity.ResolveScope(ctx, cashier.UserID, dev.BusinessID)
		if err != nil {
			return err
		}
		c.SetRequest(c.Request().WithContext(access.WithScope(ctx, sc)))
		return next(c)
	}
}

// kitchenPairing lets an owner or manager on the POS set up a kitchen
// screen for this outlet: it returns a code to enter on the kitchen device.
func (a *App) kitchenPairing(c echo.Context) error {
	ctx := c.Request().Context()
	dev, _ := access.DeviceFrom(ctx)
	cashier, ok := access.CashierFrom(ctx)
	if !ok || !cashier.Manages() {
		return httpx.NewError(http.StatusForbidden, "managers_only", "only owners and managers can add a kitchen screen")
	}
	p, err := a.Devices.CreatePairing(ctx, dev.BusinessID, dev.OutletID, "kitchen")
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, p)
}

// deviceMe tells the app what it is paired to: names for the header and
// settings screens.
func (a *App) deviceMe(c echo.Context) error {
	ctx := c.Request().Context()
	dev, _ := access.DeviceFrom(ctx)
	out, err := a.Tenant.GetOutlet(ctx, dev.OutletID)
	if err != nil {
		return err
	}
	biz, err := a.Tenant.GetBusiness(ctx, dev.BusinessID)
	if err != nil {
		return err
	}
	name, err := a.Devices.Name(ctx, dev.ID)
	if err != nil {
		return err
	}
	methods, err := a.Intents.DeviceMethods(ctx, biz.ID, out.ID, out.SettlementMode)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"payment_methods": methods,
		"device_id":       dev.ID, "device_name": name, "mode": dev.Mode,
		"outlet_id": out.ID, "outlet_name": out.Name, "time_zone": out.TimeZone,
		"address": out.Address, "npwpd": out.NPWPD, "service_rate_bp": out.ServiceRateBP, "pb1_rate_bp": out.PB1RateBP,
		"plan": out.Plan, "pro": out.Pro, "pro_trial_until": out.ProTrialUntil,
		"business_id": biz.ID, "business_name": biz.Name,
	})
}

// deviceAuth requires a device access token on app routes.
func (a *App) deviceAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		d, err := a.Devices.Authenticate(ctx, device.BearerToken(c.Request()))
		if err != nil {
			return err
		}
		ctx = access.WithDevice(ctx, access.Device{ID: d.ID, BusinessID: d.BusinessID, OutletID: d.OutletID, Mode: d.Mode})
		ctx = logx.With(ctx, map[string]string{"device_id": d.ID, "outlet_id": d.OutletID})
		c.SetRequest(c.Request().WithContext(ctx))
		return next(c)
	}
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

func (o outletAdapter) OutletBusiness(ctx context.Context, id string) (string, error) {
	out, err := o.t.GetOutlet(ctx, id)
	return out.BusinessID, err
}

func (o outletAdapter) OutletLabel(ctx context.Context, id string) (string, error) {
	out, err := o.t.GetOutlet(ctx, id)
	if err != nil {
		return "", err
	}
	b, err := o.t.GetBusiness(ctx, out.BusinessID)
	if err != nil {
		return out.Name, nil
	}
	return b.Name + " · " + out.Name, nil
}

type accountsAdapter struct{ i *identity.Service }

func (a accountsAdapter) CheckPassword(ctx context.Context, email, password string) (string, string, error) {
	return a.i.CheckPassword(ctx, email, password)
}

func (a accountsAdapter) POSGrants(ctx context.Context, userID string) ([]staff.Grant, error) {
	gs, err := a.i.POSGrants(ctx, userID)
	out := make([]staff.Grant, 0, len(gs))
	for _, g := range gs {
		out = append(out, staff.Grant{BusinessID: g.BusinessID, Role: g.Role, OutletIDs: g.OutletIDs})
	}
	return out, err
}

func (a accountsAdapter) PeopleAt(ctx context.Context, businessID, outletID string) ([]staff.Person, error) {
	ps, err := a.i.PeopleAt(ctx, businessID, outletID)
	out := make([]staff.Person, 0, len(ps))
	for _, p := range ps {
		out = append(out, staff.Person(p))
	}
	return out, err
}

func (a accountsAdapter) MatchPIN(ctx context.Context, userID, pin string) (bool, error) {
	return a.i.MatchPIN(ctx, userID, pin)
}

func (a accountsAdapter) SetPIN(ctx context.Context, userID, pin string) error {
	return a.i.SetPIN(ctx, userID, pin)
}

func (a accountsAdapter) HasPIN(ctx context.Context, userID string) (bool, error) {
	return a.i.HasPIN(ctx, userID)
}

type deviceRegistrar struct{ d *device.Service }

func (r deviceRegistrar) EnsureForInstall(ctx context.Context, businessID, outletID, installID, name string) (string, string, error) {
	reg, err := r.d.EnsureForInstall(ctx, businessID, outletID, installID, name)
	return reg.DeviceID, reg.RefreshToken, err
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

type menuAdapter struct{ *catalog.Service }

func (m menuAdapter) ApplyOrderStock(ctx context.Context, tx pgx.Tx, outlet, order, number, actor string, lines []orders.Line) error {
	var req []catalog.LineRequest
	if lines != nil {
		req = make([]catalog.LineRequest, 0, len(lines))
	}
	for _, line := range lines {
		if line.ItemID == "" {
			continue
		}
		l := catalog.LineRequest{ItemID: line.ItemID, Qty: line.Qty}
		for _, o := range line.Options {
			l.OptionIDs = append(l.OptionIDs, o.ID)
		}
		req = append(req, l)
	}
	return m.Service.ApplyOrderStock(ctx, tx, outlet, order, number, actor, req)
}

func (m menuAdapter) Price(ctx context.Context, businessID, outletID string, lines []orders.LineRequest) ([]orders.PricedLine, error) {
	req := make([]catalog.LineRequest, len(lines))
	for i, l := range lines {
		req[i] = catalog.LineRequest{ItemID: l.ItemID, Qty: l.Qty, OptionIDs: l.OptionIDs, Note: l.Note}
	}
	priced, err := m.Service.Price(ctx, businessID, outletID, req)
	out := make([]orders.PricedLine, len(priced))
	for i, p := range priced {
		opts := make([]orders.Option, len(p.Options))
		for j, o := range p.Options {
			opts[j] = orders.Option(o)
		}
		out[i] = orders.PricedLine{ItemID: p.ItemID, Name: p.Name, UnitPrice: p.UnitPrice, Qty: p.Qty, Options: opts, Note: p.Note, LineTotal: p.LineTotal}
	}
	return out, err
}

func (o outletAdapter) OutletInfo(ctx context.Context, id string) (orders.OutletInfo, error) {
	out, err := o.t.GetOutlet(ctx, id)
	return orders.OutletInfo{Settlement: out.SettlementMode, BusinessID: out.BusinessID, Name: out.Name, Address: out.Address, NPWPD: out.NPWPD, ServiceRateBP: out.ServiceRateBP,
		PB1RateBP: out.PB1RateBP, Pro: out.Pro, TimeZone: out.TimeZone, Cutoff: out.BusinessDayCutoff}, err
}

type intentAdapter struct{ i *payments.Intents }

func (a intentAdapter) CreateOrderQRIS(ctx context.Context, orderID string, amount int64, note, crid string) (orders.QRIS, error) {
	it, err := a.i.Create(ctx, payments.NewIntent{Amount: amount, Note: note, ClientRequestID: crid, OrderID: orderID})
	return orders.QRIS{IntentID: it.ID, QRString: it.QRString, QRImageURL: it.QRImageURL, Status: it.Status, ExpiresAt: it.ExpiresAt}, err
}

type cashAdapter struct{ l *ledger.Service }

func (a cashAdapter) RecordCash(ctx context.Context, orderID string, amount int64, note, crid string) (string, error) {
	e, err := a.l.RecordCashSale(ctx, ledger.CashSale{Amount: amount, Note: note, ClientRequestID: crid, OrderID: orderID})
	return e.ID, err
}

// Only customer-facing fields cross the public menu boundary.
func (m menuAdapter) GuestMenu(ctx context.Context, biz, out string) (any, error) {
	menu, err := m.MenuFor(ctx, biz, out, false)
	if err != nil {
		return nil, err
	}
	items := []any{}
	for _, it := range menu.Items {
		if !it.Available || it.Hidden || it.Sellable != nil && *it.Sellable <= 0 {
			continue
		}
		groups := []any{}
		for _, g := range it.OptionGroups {
			options := []any{}
			for _, o := range g.Options {
				if o.Sellable != nil && *o.Sellable <= 0 {
					continue
				}
				options = append(options, map[string]any{"id": o.ID, "name": o.Name, "price_delta": o.PriceDelta})
			}
			groups = append(groups, map[string]any{"id": g.ID, "name": g.Name, "min_select": g.MinSelect, "max_select": g.MaxSelect, "options": options})
		}
		items = append(items, map[string]any{"id": it.ID, "name": it.Name, "description": it.Description, "category_id": it.CategoryID, "price": it.Price, "option_groups": groups})
	}
	return map[string]any{"categories": menu.Categories, "items": items}, nil
}

func (a intentAdapter) PendingOrderQR(ctx context.Context, orderID string, due int64) (string, error) {
	return a.i.PendingOrderQR(ctx, orderID, due)
}

func (a intentAdapter) GuestQRReady(ctx context.Context, info orders.OutletInfo, outlet string) (bool, error) {
	m, err := a.i.DeviceMethods(ctx, info.BusinessID, outlet, info.Settlement)
	return m.Dynamic, err
}
