package e2e

import (
	"net/http"
	"testing"
	"time"
)

func TestProOrders(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	e.call(http.MethodPatch, base+"/outlets/"+tebet, owner, map[string]any{"service_rate_bp": 500, "pb1_rate_bp": 1000, "address": "Jl. Tebet Raya 1"}, http.StatusOK)

	// Menu: categories, items with variants and add-ons, outlet override, sold out.
	kopi := e.call(http.MethodPost, base+"/categories", owner, map[string]any{"name": "Kopi", "sort": 1}, http.StatusCreated)["id"].(string)
	makanan := e.call(http.MethodPost, base+"/categories", owner, map[string]any{"name": "Makanan", "sort": 2}, http.StatusCreated)["id"].(string)
	kopiSusu := e.call(http.MethodPost, base+"/items", owner, map[string]any{
		"category_id": kopi, "name": "Kopi Susu Senja", "base_price": 22000,
		"option_groups": []map[string]any{
			{"name": "Suhu", "min_select": 1, "max_select": 1, "options": []map[string]any{{"name": "Es"}, {"name": "Panas"}}},
			{"name": "Tambahan", "min_select": 0, "max_select": 2, "options": []map[string]any{{"name": "Extra shot", "price_delta": 5000}, {"name": "Less sugar"}}},
		},
	}, http.StatusCreated)["id"].(string)
	croissant := e.call(http.MethodPost, base+"/items", owner, map[string]any{"category_id": makanan, "name": "Croissant", "base_price": 24000}, http.StatusCreated)["id"].(string)
	americano := e.call(http.MethodPost, base+"/items", owner, map[string]any{"category_id": kopi, "name": "Americano", "base_price": 20000}, http.StatusCreated)["id"].(string)
	matcha := e.call(http.MethodPost, base+"/items", owner, map[string]any{"category_id": kopi, "name": "Matcha Latte", "base_price": 28000}, http.StatusCreated)["id"].(string)
	e.call(http.MethodPut, base+"/items/"+americano+"/outlets/"+tebet, owner, map[string]any{"price": 21000, "available": true}, http.StatusNoContent)
	e.call(http.MethodPut, base+"/items/"+matcha+"/outlets/"+tebet, owner, map[string]any{"available": false}, http.StatusNoContent)
	e.call(http.MethodPost, base+"/items", owner, map[string]any{"name": "Rusak", "base_price": 1000,
		"option_groups": []map[string]any{{"name": "X", "min_select": 2, "max_select": 1, "options": []map[string]any{{"name": "a"}}}}}, http.StatusBadRequest)

	dev, staffTok, _ := e.cashierLogin(owner, base, "Rina", tebet)
	shift := e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 100000}, http.StatusCreated)["id"]
	_ = shift

	var kopiEs, kopiLess, kopiShot string
	t.Run("app menu resolves outlet prices and stock, with ETag", func(t *testing.T) {
		m := e.app(http.MethodGet, "/menu", dev, "", nil, http.StatusOK)
		items := map[string]map[string]any{}
		for _, x := range m["items"].([]any) {
			it := x.(map[string]any)
			items[it["id"].(string)] = it
		}
		if items[americano]["price"].(float64) != 21000 || items[matcha]["available"] != false || len(m["categories"].([]any)) != 2 {
			t.Fatalf("menu %v", m)
		}
		for _, g := range items[kopiSusu]["option_groups"].([]any) {
			for _, o := range g.(map[string]any)["options"].([]any) {
				op := o.(map[string]any)
				switch op["name"] {
				case "Es":
					kopiEs = op["id"].(string)
				case "Less sugar":
					kopiLess = op["id"].(string)
				case "Extra shot":
					kopiShot = op["id"].(string)
				}
			}
		}
		req, _ := http.NewRequest(http.MethodGet, e.api.URL+"/v1/app/menu", nil)
		req.Header.Set("Authorization", "Bearer "+dev)
		req.Header.Set("If-None-Match", `"`+m["version"].(string)+`"`)
		resp, _ := http.DefaultClient.Do(req)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotModified {
			t.Fatalf("ETag: %d", resp.StatusCode)
		}
	})

	cart := func(crid string) map[string]any {
		return map[string]any{"client_request_id": crid, "type": "dine_in", "table_label": "Meja 4", "lines": []map[string]any{
			{"item_id": kopiSusu, "qty": 2, "option_ids": []string{kopiEs, kopiLess}},
			{"item_id": croissant, "qty": 1, "note": "Dipanaskan"},
		}}
	}

	t.Run("Basic outlet: orders need Pro", func(t *testing.T) {
		e.app(http.MethodPost, "/orders", dev, staffTok, cart("o0"), http.StatusPaymentRequired)
		o := e.call(http.MethodPost, base+"/outlets/"+tebet+"/pro-trial", owner, nil, http.StatusOK)
		if o["pro"] != true {
			t.Fatalf("trial %v", o)
		}
		e.call(http.MethodPost, base+"/outlets/"+tebet+"/pro-trial", owner, nil, http.StatusConflict)
	})

	t.Run("server prices the cart: service 5% then PB1 10%", func(t *testing.T) {
		o := e.app(http.MethodPost, "/orders", dev, staffTok, cart("o1"), http.StatusCreated)
		if o["subtotal"].(float64) != 68000 || o["service"].(float64) != 3400 || o["tax"].(float64) != 7140 || o["total"].(float64) != 78540 {
			t.Fatalf("totals %v", o)
		}
		if o["number"] != "A-0001" || o["status"] != "awaiting_payment" || len(o["lines"].([]any)) != 2 {
			t.Fatalf("order %v", o)
		}
		again := e.app(http.MethodPost, "/orders", dev, staffTok, cart("o1"), http.StatusCreated)
		if again["id"] != o["id"] {
			t.Fatal("retry created a second order")
		}
		// Cash: 100.000 for 78.540, change 21.460; ledger records the order.
		paid := e.app(http.MethodPost, "/orders/"+o["id"].(string)+"/pay/cash", dev, staffTok, map[string]any{"tendered": 100000, "client_request_id": "c1"}, http.StatusOK)
		p := paid["payments"].([]any)[0].(map[string]any)
		if paid["status"] != "paid" || p["change"].(float64) != 21460 || p["amount"].(float64) != 78540 {
			t.Fatalf("cash payment %v", paid)
		}
		var note, orderID string
		_ = e.pool.QueryRow(e.ctx, `select note, coalesce(order_id, '') from ledger.entry where method = 'cash' and amount = 78540`).Scan(&note, &orderID)
		if note != "Pesanan A-0001" || orderID != o["id"] {
			t.Fatalf("ledger note %q order %q", note, orderID)
		}
		e.app(http.MethodPost, "/orders/"+o["id"].(string)+"/cancel", dev, staffTok, nil, http.StatusConflict)
	})

	t.Run("bad carts are refused", func(t *testing.T) {
		e.app(http.MethodPost, "/orders", dev, staffTok, map[string]any{"client_request_id": "b1", "lines": []map[string]any{{"item_id": matcha, "qty": 1}}}, http.StatusConflict)
		e.app(http.MethodPost, "/orders", dev, staffTok, map[string]any{"client_request_id": "b2", "lines": []map[string]any{{"item_id": kopiSusu, "qty": 1}}}, http.StatusBadRequest) // Suhu required
		e.app(http.MethodPost, "/orders", dev, staffTok, map[string]any{"client_request_id": "b3", "lines": []map[string]any{{"item_id": croissant, "qty": 1, "option_ids": []string{kopiShot}}}}, http.StatusBadRequest)
	})

	t.Run("QRIS pays the order through the normal payment pipeline", func(t *testing.T) {
		phone := e.connect(dev)
		o := e.app(http.MethodPost, "/orders", dev, staffTok, map[string]any{"client_request_id": "o2", "type": "take_away", "lines": []map[string]any{
			{"item_id": kopiSusu, "qty": 1, "option_ids": []string{kopiEs, kopiShot}}, {"item_id": americano, "qty": 1}}}, http.StatusCreated)
		if o["number"] != "A-0002" || o["subtotal"].(float64) != 27000+21000 {
			t.Fatalf("order 2 %v", o)
		}
		q := e.app(http.MethodPost, "/orders/"+o["id"].(string)+"/pay/qris", dev, staffTok, map[string]any{}, http.StatusCreated)
		if q["qr_string"] == "" || q["status"] != "pending" {
			t.Fatalf("qris %v", q)
		}
		e.webhook(paidIntent("evt-o2", "tx-o2", q["id"].(string), int64(o["total"].(float64))), true)
		d := phone.delivery(5 * time.Second)
		if d["order_ref"] != o["id"] {
			t.Fatalf("delivery %v", d)
		}
		phone.ack(d)
		got := e.app(http.MethodGet, "/orders/"+o["id"].(string), dev, "", nil, http.StatusOK)
		if got["status"] != "paid" || got["payments"].([]any)[0].(map[string]any)["method"] != "qris" {
			t.Fatalf("order after QRIS %v", got)
		}
		var qrisOrder string
		_ = e.pool.QueryRow(e.ctx, `select coalesce(order_id, '') from ledger.entry where method = 'qris_dynamic'`).Scan(&qrisOrder)
		if qrisOrder != o["id"] {
			t.Fatalf("QRIS ledger order %q", qrisOrder)
		}
	})

	t.Run("cancel an unpaid order; today's list", func(t *testing.T) {
		o := e.app(http.MethodPost, "/orders", dev, staffTok, map[string]any{"client_request_id": "o3", "lines": []map[string]any{{"item_id": croissant, "qty": 1}}}, http.StatusCreated)
		e.app(http.MethodPost, "/orders/"+o["id"].(string)+"/cancel", dev, staffTok, nil, http.StatusOK)
		list := e.app(http.MethodGet, "/orders", dev, "", nil, http.StatusOK)["orders"].([]any)
		if len(list) != 3 || list[0].(map[string]any)["status"] != "cancelled" {
			t.Fatalf("today %v", list)
		}
	})

	t.Run("portal menu shows the outlet override", func(t *testing.T) {
		m := e.call(http.MethodGet, base+"/menu?outlet_id="+tebet, owner, nil, http.StatusOK)
		found := false
		for _, x := range m["items"].([]any) {
			it := x.(map[string]any)
			if it["id"] == americano && it["base_price"].(float64) == 20000 && it["outlet_price"].(float64) == 21000 {
				found = true
			}
		}
		if !found {
			t.Fatalf("portal menu %v", m)
		}
	})
}
