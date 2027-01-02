package orders

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

const pendingSQL = "scan_key is not null and not rejected and order_id is null and created_at > now()-interval '30 minutes'"

var scanClosed = httpx.NewError(409, "request_closed", "request is no longer pending")

type scanRequest struct {
	QR       bool          `json:"wants_qris"`
	ID       string        `json:"id"`
	Key      string        `json:"-"`
	Label    string        `json:"table_label"`
	Customer string        `json:"customer_name"`
	Lines    []LineRequest `json:"-"`
	Priced   []PricedLine  `json:"lines"`
	Total    int64         `json:"total"`
}

func (s *Service) SetScan(c echo.Context) error {
	ctx := c.Request().Context()
	sc, err := access.RequireAdmin(ctx)
	outlet := c.Param("outlet_id")
	if err != nil || !sc.Allows(outlet) {
		return access.ErrForbidden
	}
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if c.Bind(&in) != nil || in.Enabled == nil {
		return httpx.BadRequest("enabled required")
	}
	var key string
	if *in.Enabled {
		info, err := s.outlets.OutletInfo(ctx, outlet)
		if err != nil || info.BusinessID != sc.BusinessID {
			return httpx.ErrNotFound
		}
		if !info.Pro {
			return ErrPlanRequired
		}
		key, err = token()
		if err != nil {
			return err
		}
	}
	tag, err := s.pool.Exec(ctx, "update orders.outlet_table set scan_key=nullif($1,'') where business_id=$2 and outlet_id=$3 and id=$4", key, sc.BusinessID, outlet, c.Param("table_id"))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return httpx.ErrNotFound
	}
	return c.JSON(200, echo.Map{"scan_key": key})
}

// Capabilities are sent in JSON bodies so they stay out of access logs.
func (s *Service) RegisterScan(g *echo.Group) {
	g.POST("/menu", func(c echo.Context) error { return s.scanGuest(c, true) })
	g.POST("/submit", func(c echo.Context) error { return s.scanGuest(c, false) })
	g.POST("/status", s.scanStatus)
}

type guestInput struct {
	QR       bool          `json:"wants_qris"`
	Key      string        `json:"key"`
	Guest    string        `json:"guest"`
	Customer string        `json:"customer_name"`
	Lines    []LineRequest `json:"lines"`
	Total    int64         `json:"total"`
}

func (s *Service) scanGuest(c echo.Context, menuOnly bool) error {
	ctx := c.Request().Context()
	var in guestInput
	if c.Bind(&in) != nil || len(in.Key) != 24 {
		return httpx.ErrNotFound
	}
	var outlet, label string
	err := s.pool.QueryRow(ctx, "select outlet_id,label from orders.outlet_table where scan_key=$1", in.Key).Scan(&outlet, &label)
	if err != nil {
		return httpx.ErrNotFound
	}
	info, err := s.outlets.OutletInfo(ctx, outlet)
	if err != nil {
		return err
	}
	if !info.Pro {
		return ErrPlanRequired
	}
	var qr bool
	if menuOnly || in.QR {
		qr, err = s.payments.GuestQRReady(ctx, info, outlet)
		if err != nil {
			return err
		}
	}
	if menuOnly {
		menu, err := s.menu.GuestMenu(ctx, info.BusinessID, outlet)
		if err != nil {
			return err
		}
		return c.JSON(200, echo.Map{"qris_enabled": qr, "menu": menu, "outlet": info.Name, "table": label, "service_bp": info.ServiceRateBP, "tax_bp": info.PB1RateBP})
	}
	in.Customer = strings.TrimSpace(in.Customer)
	if len(in.Guest) != 36 || in.Customer == "" || len(in.Customer) > 60 || len(in.Lines) > 30 {
		return httpx.BadRequest("invalid order")
	}
	for _, l := range in.Lines {
		if l.ItemID == "" || l.Amount != 0 || l.Name != "" || l.Qty < 1 || l.Qty > 50 || len(l.Note) > 200 {
			return httpx.BadRequest("invalid item")
		}
	}
	priced, err := s.priceLines(ctx, info.BusinessID, outlet, in.Lines)
	if err != nil {
		return err
	}
	var subtotal int64
	for _, line := range priced {
		subtotal += line.LineTotal
	}
	_, _, total := Totals(subtotal, 0, info.ServiceRateBP, info.PB1RateBP)
	if total != in.Total || total <= 0 {
		return httpx.NewError(409, "menu_changed", "price changed")
	}
	if in.QR && (!qr || total < 1000 || total > 10000000) {
		return httpx.NewError(409, "payment_disabled", "QRIS unavailable")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var tableID string
	if err = tx.QueryRow(ctx, "select id from orders.outlet_table where scan_key=$1 for update", in.Key).Scan(&tableID); err != nil {
		return httpx.ErrNotFound
	}
	var retry, busy bool
	err = tx.QueryRow(ctx, "select exists(select 1 from orders.scan_request where guest_key=$1 and scan_key=$2),exists(select 1 from orders.scan_request where scan_key=$2 and "+pendingSQL+")", in.Guest, in.Key).Scan(&retry, &busy)
	if err != nil {
		return err
	}
	if retry {
		return c.JSON(200, echo.Map{"submitted": true})
	}
	_, err = s.openBillAt(ctx, tx, outlet, label)
	if busy || err == nil {
		return httpx.NewError(409, "table_busy", "table busy")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = tx.Exec(ctx, `insert into orders.scan_request(id,guest_key,scan_key,outlet_id,label,customer_name,lines,priced,total,wants_qris)
 values($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, ids.New("scan"), in.Guest, in.Key, outlet, label, in.Customer, in.Lines, priced, total, in.QR)
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return c.JSON(201, echo.Map{"submitted": true})
}

func (s *Service) scanStatus(c echo.Context) error {
	var in guestInput
	if c.Bind(&in) != nil || len(in.Guest) != 36 {
		return httpx.ErrNotFound
	}
	var state, number, orderID, kitchen string
	var total int64
	err := s.pool.QueryRow(c.Request().Context(), `select case when r.order_id is not null then o.status
 when rejected then 'rejected' when scan_key is null or r.created_at<=now()-interval '30 minutes' then 'expired' else 'pending' end,
 coalesce(r.order_id,''),coalesce(o.number,''), coalesce(o.total-o.paid_amount,r.total),coalesce(b.status,'')
 from orders.scan_request r left join orders."order" o on o.id=r.order_id left join orders.order_batch b on b.order_id=o.id and b.batch=1
 where guest_key=$1 and r.created_at>now()-interval '1 day'`, in.Guest).Scan(&state, &orderID, &number, &total, &kitchen)
	if errors.Is(err, pgx.ErrNoRows) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	result := echo.Map{"kitchen": kitchen, "status": state, "number": number, "due": total}
	if state == "awaiting_payment" && total > 0 {
		code, err := s.payments.PendingOrderQR(c.Request().Context(), orderID, total)
		if err != nil {
			return err
		}
		if code != "" {
			result["qris"] = code
		}
	}
	return c.JSON(200, result)
}

func (s *Service) registerInbox(g *echo.Group) {
	g.GET("/scan-requests", func(c echo.Context) error {
		ctx := c.Request().Context()
		dev, _ := access.DeviceFrom(ctx)
		rows, err := s.pool.Query(ctx, "select id,label,customer_name,priced,total,wants_qris from orders.scan_request where outlet_id=$1 and "+pendingSQL+" order by created_at", dev.OutletID)
		if err != nil {
			return err
		}
		requests, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (scanRequest, error) {
			var r scanRequest
			err := row.Scan(&r.ID, &r.Label, &r.Customer, &r.Priced, &r.Total, &r.QR)
			return r, err
		})
		if err != nil {
			return err
		}
		return c.JSON(200, echo.Map{"requests": requests})
	})
	g.POST("/scan-requests/:id/reject", func(c echo.Context) error {
		ctx := c.Request().Context()
		dev, _ := access.DeviceFrom(ctx)
		tag, err := s.pool.Exec(ctx, "update orders.scan_request set rejected=true where id=$1 and outlet_id=$2 and "+pendingSQL, c.Param("id"), dev.OutletID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return scanClosed
		}
		return c.JSON(200, echo.Map{"rejected": true})
	})
	g.POST("/scan-requests/:id/accept", func(c echo.Context) error {
		ctx := c.Request().Context()
		dev, _ := access.DeviceFrom(ctx)
		var r scanRequest
		err := s.pool.QueryRow(ctx, "select id,scan_key,label,customer_name,lines,priced,total from orders.scan_request where id=$1 and outlet_id=$2 and "+pendingSQL, c.Param("id"), dev.OutletID).Scan(&r.ID, &r.Key, &r.Label, &r.Customer, &r.Lines, &r.Priced, &r.Total)
		if errors.Is(err, pgx.ErrNoRows) {
			return scanClosed
		}
		if err != nil {
			return err
		}
		o, err := s.create(ctx, NewOrder{ClientRequestID: r.ID, Type: "dine_in", TableLabel: r.Label, CustomerName: r.Customer, Lines: r.Lines, SendToKitchen: true}, &r)
		var busy *TableBusy
		if errors.As(err, &busy) {
			return httpx.NewError(409, "table_busy", "table busy")
		}
		if err != nil {
			return err
		}
		return c.JSON(200, o)
	})
}
