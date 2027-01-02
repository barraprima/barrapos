package orders

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// Table is a table of an outlet. In the app it carries its open bill.
type Table struct {
	ID       string    `json:"id"`
	OutletID string    `json:"outlet_id"`
	Label    string    `json:"label"`
	Sort     int       `json:"sort"`
	ScanKey  string    `json:"scan_key,omitempty"`
	OpenBill *OpenBill `json:"open_bill,omitempty"`
}

// OpenBill summarises the unpaid order at a table.
type OpenBill struct {
	OrderID   string    `json:"order_id"`
	Number    string    `json:"number"`
	Total     int64     `json:"total"`
	Items     int       `json:"items"`
	CreatedAt time.Time `json:"created_at"`
}

// OpenBillCount counts unpaid orders at an outlet (shift close check).
func (s *Service) OpenBillCount(ctx context.Context, outletID string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `select count(*) from orders."order" where outlet_id = $1 and status = 'awaiting_payment'`, outletID).Scan(&n)
	return n, err
}

// Tables lists the tables of the device's outlet with their open bills.
func (s *Service) Tables(ctx context.Context) ([]Table, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return nil, httpx.ErrUnauthorized
	}
	rows, err := s.pool.Query(ctx, `
		select t.id, t.outlet_id, t.label, t.sort, o.id, o.number, o.total, o.created_at,
			(select coalesce(sum(qty), 0) from orders.order_line l where l.order_id = o.id)
		from orders.outlet_table t
		left join lateral (
			select id, number, total, created_at from orders."order"
			where outlet_id = t.outlet_id and table_label = t.label and type = 'dine_in' and status = 'awaiting_payment'
			order by created_at limit 1) o on true
		where t.outlet_id = $1 order by t.sort, t.label`, dev.OutletID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Table, error) {
		var t Table
		var orderID, number *string
		var total *int64
		var created *time.Time
		var items int
		err := r.Scan(&t.ID, &t.OutletID, &t.Label, &t.Sort, &orderID, &number, &total, &created, &items)
		if orderID != nil {
			t.OpenBill = &OpenBill{OrderID: *orderID, Number: *number, Total: *total, Items: items, CreatedAt: *created}
		}
		return t, err
	})
}

// OutletTables lists an outlet's tables for the portal.
func (s *Service) OutletTables(ctx context.Context, outletID string) ([]Table, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return nil, err
	}
	if !sc.Allows(outletID) {
		return nil, access.ErrForbidden
	}
	rows, err := s.pool.Query(ctx, `select id, outlet_id, label, sort, coalesce(scan_key,'') from orders.outlet_table
		where business_id = $1 and outlet_id = $2 order by sort, label`, sc.BusinessID, outletID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Table, error) {
		var t Table
		err := r.Scan(&t.ID, &t.OutletID, &t.Label, &t.Sort, &t.ScanKey)
		if !sc.IsAdmin() {
			t.ScanKey = ""
		}
		return t, err
	})
}

// SetOutletTables replaces the labels of an outlet's tables, in order:
// "Meja 1".."Meja 12", "Bar 1". Existing labels keep their id.
func (s *Service) SetOutletTables(ctx context.Context, outletID string, labels []string) ([]Table, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return nil, err
	}
	if !sc.Allows(outletID) || (!sc.IsAdmin() && sc.Role != access.RoleOutletManager && sc.Role != access.RoleAreaManager) {
		return nil, access.ErrForbidden
	}
	if len(labels) > 200 {
		return nil, httpx.BadRequest("at most 200 tables")
	}
	seen := map[string]bool{}
	clean := make([]string, 0, len(labels))
	for _, l := range labels {
		l = strings.TrimSpace(l)
		if l == "" || len(l) > 20 {
			return nil, httpx.BadRequest("a table label is 1 to 20 characters")
		}
		if seen[l] {
			return nil, httpx.NewError(http.StatusBadRequest, "duplicate_table", l+" is listed twice")
		}
		seen[l] = true
		clean = append(clean, l)
	}
	info, err := s.outlets.OutletInfo(ctx, outletID)
	if err != nil || info.BusinessID != sc.BusinessID {
		return nil, httpx.ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from orders.outlet_table where outlet_id = $1 and not (label = any($2))`, outletID, clean); err != nil {
		return nil, err
	}
	for i, l := range clean {
		if _, err := tx.Exec(ctx, `
			insert into orders.outlet_table (id, business_id, outlet_id, label, sort) values ($1, $2, $3, $4, $5)
			on conflict (outlet_id, label) do update set sort = excluded.sort`, ids.New("tbl"), sc.BusinessID, outletID, l, i); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.OutletTables(ctx, outletID)
}
