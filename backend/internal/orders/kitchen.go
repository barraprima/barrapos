package orders

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// The kitchen screen is a device paired in kitchen mode, not a person: it
// shows tickets and moves them along, and never touches money.

// Ticket is one batch of an order, as the kitchen sees it.
type Ticket struct {
	OrderID    string        `json:"order_id"`
	Number     string        `json:"number"`
	Batch      int           `json:"batch"`
	Type       string        `json:"type"`
	TableLabel string        `json:"table_label,omitempty"`
	Customer   string        `json:"customer_name,omitempty"`
	Status     string        `json:"status"`
	SentAt     time.Time     `json:"sent_at"`
	ReadyAt    *time.Time    `json:"ready_at,omitempty"`
	Lines      []KitchenLine `json:"lines"`
}

// KitchenLine is what to cook: no prices.
type KitchenLine struct {
	ItemID  string   `json:"item_id"`
	Name    string   `json:"name"`
	Qty     int      `json:"qty"`
	Options []Option `json:"options"`
	Note    string   `json:"note,omitempty"`
}

var (
	errKitchenOnly = httpx.NewError(http.StatusForbidden, "kitchen_only", "only a kitchen screen can do this")
	nextStatus     = map[string]string{"new": "cooking", "cooking": "ready", "ready": "served"}
)

func kitchenDevice(ctx context.Context) (access.Device, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return dev, httpx.ErrUnauthorized
	}
	if dev.Mode != "kitchen" {
		return dev, errKitchenOnly
	}
	return dev, nil
}

// KitchenTickets lists sent tickets not yet served at the device's outlet,
// oldest first, plus tickets served in the last 10 minutes (to undo).
// Lines without a menu item (custom amounts) are not kitchen work; a
// ticket of only such lines is left out.
func (s *Service) KitchenTickets(ctx context.Context) ([]Ticket, error) {
	dev, err := kitchenDevice(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		select o.id, o.number, b.batch, o.type, o.table_label, o.customer_name, b.status, b.sent_at, b.ready_at,
			coalesce(json_agg(json_build_object('item_id', l.item_id, 'name', l.name, 'qty', l.qty, 'options', l.options, 'note', l.note)
				order by l.sort), '[]')
		from orders.order_batch b
		join orders."order" o on o.id = b.order_id
		join orders.order_line l on l.order_id = b.order_id and l.batch = b.batch and l.item_id is not null
		where o.outlet_id = $1 and o.status <> 'cancelled' and b.sent_at is not null
		  and b.sent_at > now() - interval '18 hours'
		  and (b.status <> 'served' or b.served_at > now() - interval '10 minutes')
		group by o.id, b.order_id, b.batch
		order by b.sent_at`, dev.OutletID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Ticket, error) {
		var t Ticket
		var lines []byte
		if err := r.Scan(&t.OrderID, &t.Number, &t.Batch, &t.Type, &t.TableLabel, &t.Customer, &t.Status, &t.SentAt, &t.ReadyAt, &lines); err != nil {
			return t, err
		}
		return t, json.Unmarshal(lines, &t.Lines)
	})
}

// SetTicketStatus moves a ticket one step (new, cooking, ready, served),
// or back one step to undo a mistaken tap.
func (s *Service) SetTicketStatus(ctx context.Context, orderID string, batch int, status string) (Ticket, error) {
	dev, err := kitchenDevice(ctx)
	if err != nil {
		return Ticket{}, err
	}
	var current string
	err = s.pool.QueryRow(ctx, `
		select b.status from orders.order_batch b join orders."order" o on o.id = b.order_id
		where b.order_id = $1 and b.batch = $2 and o.outlet_id = $3 and b.sent_at is not null`, orderID, batch, dev.OutletID).Scan(&current)
	if db.IsNoRows(err) {
		return Ticket{}, httpx.ErrNotFound
	}
	if err != nil {
		return Ticket{}, err
	}
	if nextStatus[current] != status && nextStatus[status] != current {
		return Ticket{}, httpx.NewError(http.StatusConflict, "bad_transition", "a ticket moves new, cooking, ready, served")
	}
	_, err = s.pool.Exec(ctx, `
		update orders.order_batch set status = $3,
			cooking_at = case when $3 = 'cooking' then now() else cooking_at end,
			ready_at = case when $3 = 'ready' then now() when $3 in ('new', 'cooking') then null else ready_at end,
			served_at = case when $3 = 'served' then now() else null end
		where order_id = $1 and batch = $2`, orderID, batch, status)
	if err != nil {
		return Ticket{}, err
	}
	ts, err := s.KitchenTickets(ctx)
	for _, t := range ts {
		if t.OrderID == orderID && t.Batch == batch {
			return t, err
		}
	}
	return Ticket{OrderID: orderID, Batch: batch, Status: status}, err
}
