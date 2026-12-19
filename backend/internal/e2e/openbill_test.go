package e2e

import (
	"net/http"
	"testing"
)

// Table service: an open bill per table, items added in batches, custom
// "Nominal" lines, then payment frees the table.
func TestOpenBills(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	e.call(http.MethodPost, base+"/outlets/"+tebet+"/pro-trial", owner, nil, http.StatusOK)
	americano := e.call(http.MethodPost, base+"/items", owner, map[string]any{"name": "Americano", "base_price": 20000}, http.StatusCreated)["id"].(string)

	e.call(http.MethodPut, base+"/outlets/"+tebet+"/tables", owner, map[string]any{"labels": []string{"Meja 1", "Meja 1"}}, http.StatusBadRequest)
	ts := e.call(http.MethodPut, base+"/outlets/"+tebet+"/tables", owner, map[string]any{"labels": []string{"Meja 1", "Meja 2", "Bar 1"}}, http.StatusOK)["tables"].([]any)
	if len(ts) != 3 || ts[2].(map[string]any)["label"] != "Bar 1" {
		t.Fatalf("tables %v", ts)
	}
	e.call(http.MethodPut, base+"/outlets/"+tebet+"/tables", owner, map[string]any{"labels": []string{"Meja 1", "Meja 2"}}, http.StatusOK)

	dev, staffTok, _ := e.cashierLogin(owner, base, "Rina", tebet)
	e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 0}, http.StatusCreated)

	o := e.app(http.MethodPost, "/orders", dev, staffTok, map[string]any{"client_request_id": "m1", "type": "dine_in", "table_label": "Meja 1",
		"lines": []map[string]any{{"item_id": americano, "qty": 2}, {"name": "Titipan kue", "amount": 15000}}}, http.StatusCreated)
	if o["subtotal"].(float64) != 55000 || o["lines"].([]any)[1].(map[string]any)["item_id"] != "" {
		t.Fatalf("order %v", o)
	}
	id := o["id"].(string)
	e.app(http.MethodPost, "/orders", dev, staffTok, map[string]any{"client_request_id": "bad", "lines": []map[string]any{{"name": "x", "amount": 0}}}, http.StatusBadRequest)

	busy := e.app(http.MethodPost, "/orders", dev, staffTok, map[string]any{"client_request_id": "m2", "type": "dine_in", "table_label": "Meja 1",
		"lines": []map[string]any{{"item_id": americano, "qty": 1}}}, http.StatusConflict)
	if errCode(busy) != "table_busy" || busy["error"].(map[string]any)["order_id"] != id {
		t.Fatalf("busy %v", busy)
	}

	tables := e.app(http.MethodGet, "/tables", dev, "", nil, http.StatusOK)["tables"].([]any)
	m1 := tables[0].(map[string]any)
	if len(tables) != 2 || m1["open_bill"].(map[string]any)["order_id"] != id || m1["open_bill"].(map[string]any)["items"].(float64) != 3 || tables[1].(map[string]any)["open_bill"] != nil {
		t.Fatalf("app tables %v", tables)
	}

	add := map[string]any{"client_request_id": "b2", "lines": []map[string]any{{"item_id": americano, "qty": 1, "note": "tanpa gula"}}}
	got := e.app(http.MethodPost, "/orders/"+id+"/lines", dev, staffTok, add, http.StatusOK)
	again := e.app(http.MethodPost, "/orders/"+id+"/lines", dev, staffTok, add, http.StatusOK)
	lines := again["lines"].([]any)
	if got["subtotal"].(float64) != 75000 || again["subtotal"].(float64) != 75000 || len(lines) != 3 || lines[2].(map[string]any)["batch"].(float64) != 2 {
		t.Fatalf("after add %v", again)
	}

	closeReq := map[string]any{"counted_cash": 0}
	if busy := e.app(http.MethodPost, "/shifts/close", dev, staffTok, closeReq, http.StatusConflict); errCode(busy) != "open_bills" {
		t.Fatalf("close with open bill %v", busy)
	}
	e.app(http.MethodPost, "/shifts/close", dev, staffTok, map[string]any{"counted_cash": 0, "force": true}, http.StatusConflict) // cashiers cannot force

	e.app(http.MethodPost, "/orders/"+id+"/pay/cash", dev, staffTok, map[string]any{"tendered": 75000, "client_request_id": "pay1"}, http.StatusOK)
	e.app(http.MethodPost, "/orders/"+id+"/lines", dev, staffTok, map[string]any{"client_request_id": "b3", "lines": []map[string]any{{"item_id": americano, "qty": 1}}}, http.StatusConflict)
	tables = e.app(http.MethodGet, "/tables", dev, "", nil, http.StatusOK)["tables"].([]any)
	if tables[0].(map[string]any)["open_bill"] != nil {
		t.Fatalf("table still busy %v", tables)
	}
	e.app(http.MethodPost, "/shifts/close", dev, staffTok, map[string]any{"counted_cash": 75000}, http.StatusOK)
}
