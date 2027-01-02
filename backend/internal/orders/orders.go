// Package orders owns Pro orders: cart checkout at the cashier, totals
// with service charge and PB1, payments (QRIS or cash) and receipts.
package orders

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/bizday"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
)

// --- what this module needs from others (adapters in app) ---------------

type LineRequest struct {
	ItemID    string   `json:"item_id"`
	Qty       int      `json:"qty"`
	OptionIDs []string `json:"option_ids"`
	Note      string   `json:"note"`
	// A custom line ("Nominal") has no item_id: a name and an amount.
	Name   string `json:"name,omitempty"`
	Amount int64  `json:"amount,omitempty"`
}

type Option struct {
	ID         string `json:"id,omitempty"`
	Group      string `json:"group"`
	Name       string `json:"name"`
	PriceDelta int64  `json:"price_delta"`
}

type PricedLine struct {
	ItemID    string   `json:"item_id"`
	Name      string   `json:"name"`
	UnitPrice int64    `json:"unit_price"`
	Qty       int      `json:"qty"`
	Options   []Option `json:"options"`
	Note      string   `json:"note,omitempty"`
	LineTotal int64    `json:"line_total"`
}

// Menu prices lines from the current menu (catalog module).
type Menu interface {
	GuestMenu(context.Context, string, string) (any, error)
	ApplyOrderStock(ctx context.Context, tx pgx.Tx, outlet, order, number, actor string, lines []Line) error
	Price(ctx context.Context, businessID, outletID string, lines []LineRequest) ([]PricedLine, error)
}

type OutletInfo struct {
	Settlement           string
	BusinessID           string
	Name, Address, NPWPD string
	ServiceRateBP        int
	PB1RateBP            int
	Pro                  bool
	TimeZone, Cutoff     string
}

// Outlets is implemented by the tenant module.
type Outlets interface {
	OutletInfo(ctx context.Context, outletID string) (OutletInfo, error)
}

type QRIS struct {
	IntentID   string    `json:"id"`
	QRString   string    `json:"qr_string"`
	QRImageURL string    `json:"qr_image_url,omitempty"`
	Status     string    `json:"status"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// Payments creates the dynamic QRIS of an order (payments module).
type Payments interface {
	GuestQRReady(context.Context, OutletInfo, string) (bool, error)
	PendingOrderQR(context.Context, string, int64) (string, error)
	CreateOrderQRIS(ctx context.Context, orderID string, amount int64, note, clientRequestID string) (QRIS, error)
}

// Cash records a cash sale in the shift (ledger module).
type Cash interface {
	RecordCash(ctx context.Context, orderID string, amount int64, note, clientRequestID string) (entryID string, err error)
}

type Service struct {
	pool     *pgxpool.Pool
	menu     Menu
	outlets  Outlets
	payments Payments
	cash     Cash
}

func NewService(pool *pgxpool.Pool, menu Menu, outlets Outlets, payments Payments, cash Cash) *Service {
	return &Service{pool: pool, menu: menu, outlets: outlets, payments: payments, cash: cash}
}

// ErrPlanRequired is returned for Pro features on a Basic outlet.
var ErrPlanRequired = httpx.NewError(http.StatusPaymentRequired, "plan_required", "this outlet needs BarraPOS Pro")

// --- model ---------------------------------------------------------------

type Line struct {
	ItemID    string   `json:"item_id"`
	Name      string   `json:"name"`
	UnitPrice int64    `json:"unit_price"`
	Qty       int      `json:"qty"`
	Options   []Option `json:"options"`
	Note      string   `json:"note,omitempty"`
	LineTotal int64    `json:"line_total"`
	Batch     int      `json:"batch"`
}

type Payment struct {
	Method    string    `json:"method"`
	Amount    int64     `json:"amount"`
	Tendered  *int64    `json:"tendered,omitempty"`
	Change    *int64    `json:"change,omitempty"`
	Issuer    string    `json:"issuer,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Order struct {
	ID            string     `json:"id"`
	OutletID      string     `json:"outlet_id"`
	Number        string     `json:"number"`
	BusinessDay   string     `json:"business_day"`
	Status        string     `json:"status"`
	Source        string     `json:"source"`
	Type          string     `json:"type"`
	TableLabel    string     `json:"table_label,omitempty"`
	CustomerName  string     `json:"customer_name,omitempty"`
	Note          string     `json:"note,omitempty"`
	Subtotal      int64      `json:"subtotal"`
	Discount      int64      `json:"discount"`
	Service       int64      `json:"service"`
	Tax           int64      `json:"tax"`
	Total         int64      `json:"total"`
	ServiceRateBP int        `json:"service_rate_bp"`
	PB1RateBP     int        `json:"pb1_rate_bp"`
	PaidAmount    int64      `json:"paid_amount"`
	MemberID      string     `json:"member_id,omitempty"`
	ReceiptToken  string     `json:"receipt_token"`
	CreatedAt     time.Time  `json:"created_at"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	Lines         []Line     `json:"lines"`
	Payments      []Payment  `json:"payments"`
	Batches       []Batch    `json:"batches"`
}

// Batch is a kitchen ticket's state, as the cashier sees it.
type Batch struct {
	Batch  int        `json:"batch"`
	Status string     `json:"status"` // new, cooking, ready, served
	SentAt *time.Time `json:"sent_at,omitempty"`
}

// Totals computes service and PB1 (SYSTEM_DESIGN 6): service on subtotal
// after discount; PB1 on that plus service; each rounded half up.
func Totals(subtotal, discount int64, serviceBP, pb1BP int) (service, tax, total int64) {
	base := subtotal - discount
	service = roundBP(base, serviceBP)
	tax = roundBP(base+service, pb1BP)
	return service, tax, base + service + tax
}

func roundBP(v int64, bp int) int64 { return (v*int64(bp) + 5000) / 10000 }

// --- create --------------------------------------------------------------

type NewOrder struct {
	ClientRequestID string        `json:"client_request_id"`
	Type            string        `json:"type"`
	TableLabel      string        `json:"table_label"`
	CustomerName    string        `json:"customer_name"`
	Note            string        `json:"note"`
	Discount        int64         `json:"discount"`
	Lines           []LineRequest `json:"lines"`
	// SendToKitchen sends the items now (open bill). Otherwise they go to
	// the kitchen once the order is paid.
	SendToKitchen bool `json:"send_to_kitchen"`
}

// Create prices the cart on the server and stores the order, awaiting
// payment. Idempotent on (device, client_request_id).
func (s *Service) Create(ctx context.Context, in NewOrder) (Order, error) {
	return s.create(ctx, in, nil)
}

func (s *Service) create(ctx context.Context, in NewOrder, guest *scanRequest) (Order, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Order{}, httpx.ErrUnauthorized
	}
	cashier, ok := access.CashierFrom(ctx)
	if !ok {
		return Order{}, access.ErrNoCashier
	}
	if in.ClientRequestID == "" || len(in.ClientRequestID) > 64 {
		return Order{}, httpx.BadRequest("client_request_id is required")
	}
	if guest == nil {
		if existing, err := s.byClientRequest(ctx, dev.ID, in.ClientRequestID); err == nil {
			return existing, nil
		}
	}
	if in.Type == "" {
		in.Type = "dine_in"
	}
	if in.Type != "dine_in" && in.Type != "take_away" {
		return Order{}, httpx.BadRequest("type must be dine_in or take_away")
	}
	if len(in.TableLabel) > 20 || len(in.CustomerName) > 60 || len(in.Note) > 200 {
		return Order{}, httpx.BadRequest("table_label, customer_name or note is too long")
	}
	info, err := s.outlets.OutletInfo(ctx, dev.OutletID)
	if err != nil {
		return Order{}, err
	}
	if !info.Pro {
		return Order{}, ErrPlanRequired
	}
	lines, err := s.priceLines(ctx, dev.BusinessID, dev.OutletID, in.Lines)
	if err != nil {
		return Order{}, err
	}
	if label := strings.TrimSpace(in.TableLabel); label != "" && in.Type == "dine_in" {
		if open, err := s.openBillAt(ctx, s.pool, dev.OutletID, label); err == nil {
			return Order{}, &TableBusy{Code: "table_busy", Message: label + " already has an open bill", OrderID: open}
		}
	}
	o := Order{ID: ids.New("ord"), OutletID: dev.OutletID, Status: "awaiting_payment", Source: "pos", Type: in.Type,
		TableLabel: strings.TrimSpace(in.TableLabel), CustomerName: strings.TrimSpace(in.CustomerName), Note: strings.TrimSpace(in.Note),
		ServiceRateBP: info.ServiceRateBP, PB1RateBP: info.PB1RateBP, MemberID: cashier.MemberID, Payments: []Payment{}}
	for _, l := range lines {
		o.Subtotal += l.LineTotal
		o.Lines = append(o.Lines, Line{ItemID: l.ItemID, Name: l.Name, UnitPrice: l.UnitPrice, Qty: l.Qty, Options: l.Options,
			Note: l.Note, LineTotal: l.LineTotal, Batch: 1})
	}
	if in.Discount < 0 || in.Discount > o.Subtotal {
		return Order{}, httpx.BadRequest("discount must be between 0 and the subtotal")
	}
	o.Discount = in.Discount
	o.Service, o.Tax, o.Total = Totals(o.Subtotal, o.Discount, info.ServiceRateBP, info.PB1RateBP)
	if guest != nil {
		o.Source = "table"
		if o.Total != guest.Total || !reflect.DeepEqual(lines, guest.Priced) {
			return Order{}, httpx.NewError(409, "menu_changed", "menu changed")
		}
	}
	day, err := bizday.Of(time.Now(), info.TimeZone, info.Cutoff)
	if err != nil {
		return Order{}, err
	}
	o.BusinessDay = day.Format(time.DateOnly)
	if o.ReceiptToken, err = token(); err != nil {
		return Order{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if o.Type == "dine_in" && o.TableLabel != "" {
			// Serialize POS and web acceptance for the same saved table.
			var key string
			err := tx.QueryRow(ctx, "select coalesce(scan_key,'') from orders.outlet_table where outlet_id=$1 and label=$2 for update", dev.OutletID, o.TableLabel).Scan(&key)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if guest != nil && (key == "" || guest.Key != key) {
				return httpx.ErrNotFound
			}
			if id, err := s.openBillAt(ctx, tx, dev.OutletID, o.TableLabel); err == nil {
				return &TableBusy{Code: "table_busy", OrderID: id, Message: "table busy"}
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		var n int
		if err := tx.QueryRow(ctx, `
			insert into orders.counter (outlet_id, business_day, last) values ($1, $2, 1)
			on conflict (outlet_id, business_day) do update set last = orders.counter.last + 1
			returning last`, o.OutletID, o.BusinessDay).Scan(&n); err != nil {
			return err
		}
		o.Number = fmt.Sprintf("A-%04d", n)
		if err := tx.QueryRow(ctx, `
			insert into orders."order" (id, business_id, outlet_id, number, business_day, status, source, type, table_label, customer_name, note,
				subtotal, discount, service, tax, total, service_rate_bp, pb1_rate_bp, device_id, member_id, shift_id, client_request_id, receipt_token)
			values ($1, $2, $3, $4, $5, $6, $23, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
			returning created_at`,
			o.ID, dev.BusinessID, o.OutletID, o.Number, o.BusinessDay, o.Status, o.Type, o.TableLabel, o.CustomerName, o.Note,
			o.Subtotal, o.Discount, o.Service, o.Tax, o.Total, o.ServiceRateBP, o.PB1RateBP, dev.ID, cashier.MemberID, "",
			in.ClientRequestID, o.ReceiptToken, o.Source).Scan(&o.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into orders.order_batch (order_id, batch, member_id, client_request_id, sent_at)
			values ($1, 1, $2, $3, case when $4 then now() end)`,
			o.ID, cashier.MemberID, in.ClientRequestID, in.SendToKitchen); err != nil {
			return err
		}
		if err := insertLines(ctx, tx, o.ID, 0, o.Lines); err != nil {
			return err
		}
		if guest != nil {
			tag, err := tx.Exec(ctx, "update orders.scan_request set order_id=$1 where id=$2 and outlet_id=$3 and scan_key=$4 and "+pendingSQL, o.ID, guest.ID, o.OutletID, guest.Key)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return scanClosed
			}
		}
		return s.menu.ApplyOrderStock(ctx, tx, o.OutletID, o.ID, o.Number, cashier.MemberID, o.Lines)
	})
	var pgErr *pgconn.PgError
	if guest == nil && errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return s.byClientRequest(ctx, dev.ID, in.ClientRequestID)
	}
	if err != nil {
		return Order{}, err
	}
	logx.Ctx(ctx).Info().Str("order_id", o.ID).Str("number", o.Number).Int64("total", o.Total).Msg("order created")
	return o, nil
}

func insertLines(ctx context.Context, tx pgx.Tx, orderID string, sortFrom int, lines []Line) error {
	for i, l := range lines {
		opts, _ := json.Marshal(l.Options)
		if _, err := tx.Exec(ctx, `
			insert into orders.order_line (id, order_id, item_id, name, unit_price, qty, options, note, line_total, sort, batch)
			values ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9, $10, $11)`,
			ids.New("oln"), orderID, l.ItemID, l.Name, l.UnitPrice, l.Qty, opts, l.Note, l.LineTotal, sortFrom+i, l.Batch); err != nil {
			return err
		}
	}
	return nil
}

// priceLines prices menu lines from the catalog and custom "Nominal"
// lines from their amount, keeping the cart order.
func (s *Service) priceLines(ctx context.Context, businessID, outletID string, in []LineRequest) ([]PricedLine, error) {
	if len(in) == 0 || len(in) > 100 {
		return nil, httpx.BadRequest("an order needs 1 to 100 lines")
	}
	var menuLines []LineRequest
	for _, l := range in {
		if l.ItemID != "" {
			menuLines = append(menuLines, l)
		}
	}
	var priced []PricedLine
	if len(menuLines) > 0 {
		var err error
		if priced, err = s.menu.Price(ctx, businessID, outletID, menuLines); err != nil {
			return nil, err
		}
	}
	out := make([]PricedLine, 0, len(in))
	next := 0
	for _, l := range in {
		if l.ItemID != "" {
			out = append(out, priced[next])
			next++
			continue
		}
		if l.Qty == 0 {
			l.Qty = 1
		}
		name := strings.TrimSpace(l.Name)
		if name == "" {
			name = "Nominal"
		}
		if l.Amount <= 0 || l.Amount > 100_000_000 || l.Qty < 1 || l.Qty > 999 || len(name) > 60 || len(l.OptionIDs) > 0 {
			return nil, httpx.BadRequest("a custom line needs an amount between 1 and 100.000.000 and no options")
		}
		out = append(out, PricedLine{Name: name, UnitPrice: l.Amount, Qty: l.Qty, Options: []Option{},
			Note: strings.TrimSpace(l.Note), LineTotal: l.Amount * int64(l.Qty)})
	}
	return out, nil
}

// TableBusy is returned (409) when a table already has an open bill.
type TableBusy struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	OrderID string `json:"order_id"`
}

func (e *TableBusy) Error() string { return e.Code }

func (s *Service) openBillAt(ctx context.Context, q db.Querier, outletID, label string) (string, error) {
	var id string
	err := q.QueryRow(ctx, `select id from orders."order" where outlet_id = $1 and table_label = $2 and type = 'dine_in'
		and status = 'awaiting_payment' order by created_at limit 1`, outletID, label).Scan(&id)
	return id, err
}

// AddLines adds a batch of items to an open bill and reprices it. The
// batch is one kitchen ticket. Idempotent on (order, client_request_id).
type AddLines struct {
	ClientRequestID string        `json:"client_request_id"`
	Lines           []LineRequest `json:"lines"`
}

func (s *Service) AddLines(ctx context.Context, id string, in AddLines) (Order, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Order{}, httpx.ErrUnauthorized
	}
	cashier, ok := access.CashierFrom(ctx)
	if !ok {
		return Order{}, access.ErrNoCashier
	}
	if in.ClientRequestID == "" || len(in.ClientRequestID) > 64 {
		return Order{}, httpx.BadRequest("client_request_id is required")
	}
	lines, err := s.priceLines(ctx, dev.BusinessID, dev.OutletID, in.Lines)
	if err != nil {
		return Order{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var status, number string
		var discount int64
		var serviceBP, pb1BP, batch, sortFrom int
		err := tx.QueryRow(ctx, `select status, number, discount, service_rate_bp, pb1_rate_bp from orders."order"
			where id = $1 and outlet_id = $2 for update`, id, dev.OutletID).Scan(&status, &number, &discount, &serviceBP, &pb1BP)
		if db.IsNoRows(err) {
			return httpx.ErrNotFound
		}
		if err != nil {
			return err
		}
		var seen int
		_ = tx.QueryRow(ctx, `select count(*) from orders.order_batch where order_id = $1 and client_request_id = $2`, id, in.ClientRequestID).Scan(&seen)
		if seen > 0 {
			return nil // retried request
		}
		if status != "awaiting_payment" {
			return errNotPayable
		}
		if err := tx.QueryRow(ctx, `select coalesce(max(batch), 0) + 1 from orders.order_batch where order_id = $1`, id).Scan(&batch); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select count(*) from orders.order_line where order_id = $1`, id).Scan(&sortFrom); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into orders.order_batch (order_id, batch, member_id, client_request_id, sent_at) values ($1, $2, $3, $4, now())`,
			id, batch, cashier.MemberID, in.ClientRequestID); err != nil {
			return err
		}
		add := make([]Line, 0, len(lines))
		for _, l := range lines {
			add = append(add, Line{ItemID: l.ItemID, Name: l.Name, UnitPrice: l.UnitPrice, Qty: l.Qty, Options: l.Options,
				Note: l.Note, LineTotal: l.LineTotal, Batch: batch})
		}
		if err := insertLines(ctx, tx, id, sortFrom, add); err != nil {
			return err
		}
		if err := s.menu.ApplyOrderStock(ctx, tx, dev.OutletID, id, number, cashier.MemberID, add); err != nil {
			return err
		}
		var subtotal int64
		if err := tx.QueryRow(ctx, `select coalesce(sum(line_total), 0) from orders.order_line where order_id = $1`, id).Scan(&subtotal); err != nil {
			return err
		}
		service, tax, total := Totals(subtotal, discount, serviceBP, pb1BP)
		_, err = tx.Exec(ctx, `update orders."order" set subtotal = $2, service = $3, tax = $4, total = $5 where id = $1`,
			id, subtotal, service, tax, total)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return s.Get(ctx, id)
}

func token() (string, error) {
	b := make([]byte, 18)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// --- read ------------------------------------------------------------------

const orderCols = `id, outlet_id, number, to_char(business_day, 'YYYY-MM-DD'), status, source, type, table_label, customer_name, note,
	subtotal, discount, service, tax, total, service_rate_bp, pb1_rate_bp, paid_amount, member_id, receipt_token, created_at, paid_at`

func scanOrder(r pgx.Row) (Order, error) {
	var o Order
	err := r.Scan(&o.ID, &o.OutletID, &o.Number, &o.BusinessDay, &o.Status, &o.Source, &o.Type, &o.TableLabel, &o.CustomerName, &o.Note,
		&o.Subtotal, &o.Discount, &o.Service, &o.Tax, &o.Total, &o.ServiceRateBP, &o.PB1RateBP, &o.PaidAmount, &o.MemberID, &o.ReceiptToken,
		&o.CreatedAt, &o.PaidAt)
	return o, err
}

func (s *Service) load(ctx context.Context, q db.Querier, where string, args ...any) (Order, error) {
	o, err := scanOrder(q.QueryRow(ctx, `select `+orderCols+` from orders."order" `+where, args...))
	if db.IsNoRows(err) {
		return o, httpx.ErrNotFound
	}
	if err != nil {
		return o, err
	}
	rows, err := q.Query(ctx, `select coalesce(item_id, ''), name, unit_price, qty, options, note, line_total, batch from orders.order_line where order_id = $1 order by sort`, o.ID)
	if err != nil {
		return o, err
	}
	o.Lines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Line, error) {
		var l Line
		var opts []byte
		err := r.Scan(&l.ItemID, &l.Name, &l.UnitPrice, &l.Qty, &opts, &l.Note, &l.LineTotal, &l.Batch)
		_ = json.Unmarshal(opts, &l.Options)
		return l, err
	})
	if err != nil {
		return o, err
	}
	rows, err = q.Query(ctx, `select batch, status, sent_at from orders.order_batch where order_id = $1 order by batch`, o.ID)
	if err != nil {
		return o, err
	}
	if o.Batches, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Batch]); err != nil {
		return o, err
	}
	rows, err = q.Query(ctx, `select method, amount, tendered, change, issuer, created_at from orders.order_payment where order_id = $1 order by created_at`, o.ID)
	if err != nil {
		return o, err
	}
	o.Payments, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Payment, error) {
		var p Payment
		err := r.Scan(&p.Method, &p.Amount, &p.Tendered, &p.Change, &p.Issuer, &p.CreatedAt)
		return p, err
	})
	return o, err
}

func (s *Service) byClientRequest(ctx context.Context, deviceID, crid string) (Order, error) {
	return s.load(ctx, s.pool, `where device_id = $1 and client_request_id = $2`, deviceID, crid)
}

// Get returns an order of the device's outlet.
func (s *Service) Get(ctx context.Context, id string) (Order, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Order{}, httpx.ErrUnauthorized
	}
	return s.load(ctx, s.pool, `where id = $1 and outlet_id = $2`, id, dev.OutletID)
}

// ListToday lists the outlet's orders of the current business day.
func (s *Service) ListToday(ctx context.Context) ([]Order, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return nil, httpx.ErrUnauthorized
	}
	info, err := s.outlets.OutletInfo(ctx, dev.OutletID)
	if err != nil {
		return nil, err
	}
	day, err := bizday.Of(time.Now(), info.TimeZone, info.Cutoff)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `select `+orderCols+` from orders."order" where outlet_id = $1 and business_day = $2 order by created_at desc limit 500`,
		dev.OutletID, day.Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Order, error) { return scanOrder(r) })
	for i := range out {
		out[i].Lines, out[i].Payments, out[i].Batches = []Line{}, []Payment{}, []Batch{}
	}
	return out, err
}

// --- pay -----------------------------------------------------------------

var errNotPayable = httpx.NewError(http.StatusConflict, "not_payable", "this order is not awaiting payment")

// PayQRIS creates a dynamic QRIS for what is still due.
func (s *Service) PayQRIS(ctx context.Context, id, clientRequestID string) (QRIS, error) {
	o, err := s.Get(ctx, id)
	if err != nil {
		return QRIS{}, err
	}
	if o.Status != "awaiting_payment" {
		return QRIS{}, errNotPayable
	}
	due := o.Total - o.PaidAmount
	if clientRequestID == "" {
		clientRequestID = "order-" + o.ID + "-" + fmt.Sprint(due)
	}
	return s.payments.CreateOrderQRIS(ctx, o.ID, due, "Pesanan "+o.Number, clientRequestID)
}

// PayCash records cash for what is due (or a part of it) and returns the
// order with the change.
func (s *Service) PayCash(ctx context.Context, id string, tendered int64, clientRequestID string) (Order, error) {
	o, err := s.Get(ctx, id)
	if err != nil {
		return Order{}, err
	}
	if o.Status != "awaiting_payment" {
		return Order{}, errNotPayable
	}
	if tendered <= 0 || clientRequestID == "" {
		return Order{}, httpx.BadRequest("tendered and client_request_id are required")
	}
	due := o.Total - o.PaidAmount
	amount := min(tendered, due)
	change := tendered - amount
	ref, err := s.cash.RecordCash(ctx, o.ID, amount, "Pesanan "+o.Number, "order-"+clientRequestID)
	if err != nil {
		return Order{}, err
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var exists int
		_ = tx.QueryRow(ctx, `select count(*) from orders.order_payment where ledger_ref = $1`, ref).Scan(&exists)
		if exists > 0 {
			return nil // retried request: already recorded
		}
		if _, err := tx.Exec(ctx, `insert into orders.order_payment (id, order_id, method, amount, tendered, change, ledger_ref)
			values ($1, $2, 'cash', $3, $4, $5, $6)`, ids.New("opy"), o.ID, amount, tendered, change, ref); err != nil {
			return err
		}
		return s.applyPayment(ctx, tx, o.ID, amount)
	})
	if err != nil {
		return Order{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) applyPayment(ctx context.Context, tx pgx.Tx, orderID string, amount int64) error {
	_, err := tx.Exec(ctx, `
		update orders."order" set paid_amount = paid_amount + $2,
			status = case when paid_amount + $2 >= total then 'paid' else status end,
			paid_at = case when paid_amount + $2 >= total then now() else paid_at end
		where id = $1`, orderID, amount)
	if err != nil {
		return err
	}
	// A paid order sends its items to the kitchen (pay first).
	_, err = tx.Exec(ctx, `
		update orders.order_batch b set sent_at = now()
		from orders."order" o where o.id = b.order_id and o.id = $1 and o.status = 'paid' and b.sent_at is null`, orderID)
	return err
}

// OnPaymentConfirmed records a QRIS payment of an order, inside the
// payments transaction. Late payments on a cancelled order are still
// recorded (the money moved).
func (s *Service) OnPaymentConfirmed(ctx context.Context, tx pgx.Tx, e contracts.PaymentConfirmed) error {
	if e.OrderRef == "" {
		return nil
	}
	tag, err := tx.Exec(ctx, `insert into orders.order_payment (id, order_id, method, amount, payment_id, issuer)
		values ($1, $2, 'qris', $3, $4, $5) on conflict (payment_id) where payment_id is not null do nothing`,
		ids.New("opy"), e.OrderRef, e.Amount, e.PaymentID, e.Issuer)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	logx.Ctx(ctx).Info().Str("order_id", e.OrderRef).Int64("amount", e.Amount).Msg("order payment recorded")
	return s.applyPayment(ctx, tx, e.OrderRef, e.Amount)
}

// Cancel cancels an unpaid order with no payments.
func (s *Service) Cancel(ctx context.Context, id string) (Order, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Order{}, httpx.ErrUnauthorized
	}
	cashier, ok := access.CashierFrom(ctx)
	if !ok {
		return Order{}, access.ErrNoCashier
	}
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var number string
		err := tx.QueryRow(ctx, `update orders."order" set status = 'cancelled', cancelled_at = now()
 where id = $1 and outlet_id = $2 and status = 'awaiting_payment' and paid_amount = 0 returning number`, id, dev.OutletID).Scan(&number)
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusConflict, "not_cancellable", "only unpaid orders can be cancelled")
		}
		if err != nil {
			return err
		}
		return s.menu.ApplyOrderStock(ctx, tx, dev.OutletID, id, number, cashier.MemberID, nil)
	})
	if err != nil {
		return Order{}, err
	}
	return s.Get(ctx, id)
}
