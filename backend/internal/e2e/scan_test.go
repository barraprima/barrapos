package e2e

import (
	"net/http"
	"testing"
	"time"

	"github.com/barraprima/barrapos/backend/internal/platform/config"
)

func TestScanOrder(t *testing.T) {
	e := setup(t, func(c *config.Config) { c.IntentTTL = 5 * time.Minute })
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	e.call(http.MethodPost, base+"/outlets/"+tebet+"/pro-trial", owner, nil, http.StatusOK)
	americano := e.call(http.MethodPost, base+"/items", owner, map[string]any{"name": "Americano", "base_price": 20000}, http.StatusCreated)["id"].(string)

	stockPath := base + "/inventory/" + tebet + "/" + americano
	e.call("POST", stockPath, owner, map[string]any{"kind": "opening", "quantity": 4, "minimum": 1, "revision": 0, "note": "test"}, 200)
	movements := func() int { return len(e.call("GET", stockPath, owner, nil, 200)["movements"].([]any)) }
	path := base + "/outlets/" + tebet + "/tables"
	table := e.call("PUT", path, owner, map[string]any{"labels": []string{"Bar"}}, 200)["tables"].([]any)[0].(map[string]any)
	path += "/" + table["id"].(string) + "/scan"
	key := e.call("PUT", path, owner, map[string]bool{"enabled": true}, 200)["scan_key"]
	dev, staff, _ := e.cashierLogin(owner, base, "Rina", tebet)
	e.app("POST", "/shifts/open", dev, staff, map[string]int{"opening_cash": 0}, 201)
	guest := "006bb390-64f6-4a22-9876-e2e235283629"
	in := map[string]any{"key": key, "guest": guest, "customer_name": "Dina", "lines": []map[string]any{{"amount": 20000, "qty": 1}}, "total": 20000}
	scan := func(route string, status int) map[string]any {
		return e.call("POST", "/v1/scan/"+route, "", in, status)
	}
	if scan("menu", 200)["table"] != "Bar" {
		t.Fatal("wrong table")
	}
	scan("submit", 400)
	in["lines"] = []map[string]any{{"item_id": americano, "qty": 1}}
	in["total"] = 1
	scan("submit", 409)
	in["total"] = 20000
	scan("submit", 201)
	scan("submit", 200)
	if scan("status", 200)["status"] != "pending" {
		t.Fatal("pending")
	}
	inbox := func() []any { return e.app("GET", "/scan-requests", dev, staff, nil, 200)["requests"].([]any) }
	if len(inbox()) != 1 {
		t.Fatal("duplicate")
	}
	action := "/scan-requests/" + inbox()[0].(map[string]any)["id"].(string)
	other := e.call("POST", base+"/outlets", owner, map[string]any{"name": "Kemang"}, 201)["id"].(string)
	otherDev, otherStaff, _ := e.cashierLogin(owner, base, "Bima", other)
	if rows := e.app("GET", "/scan-requests", otherDev, otherStaff, nil, 200)["requests"].([]any); len(rows) != 0 {
		t.Fatal("another outlet sees the request")
	}
	e.app("POST", action+"/accept", otherDev, otherStaff, nil, 409)
	e.app("POST", action+"/reject", otherDev, otherStaff, nil, 409)
	if movements() != 1 {
		t.Fatal("stock changed before acceptance")
	}
	order := e.app("POST", action+"/accept", dev, staff, nil, 200)
	e.app("POST", action+"/accept", dev, staff, nil, 409)
	if movements() != 2 {
		t.Fatal("expected one stock deduction")
	}
	var sent int
	if err := e.pool.QueryRow(e.ctx, "select count(*) from orders.order_batch where order_id=$1 and sent_at is not null", order["id"]).Scan(&sent); err != nil || sent != 1 {
		t.Fatalf("tickets: %d, %v", sent, err)
	}
	if order["source"] != "table" || scan("status", 200)["status"] != "awaiting_payment" {
		t.Fatal(order)
	}
	e.app("POST", "/orders/"+order["id"].(string)+"/pay/cash", dev, staff, map[string]any{"tendered": 20000, "client_request_id": "scan-pay"}, 200)
	if scan("status", 200)["status"] != "paid" {
		t.Fatal("unpaid")
	}
	in["guest"] = "006bb390-64f6-4a22-9876-e2e235283630"
	scan("submit", 201)
	e.app("POST", "/scan-requests/"+inbox()[0].(map[string]any)["id"].(string)+"/reject", dev, staff, nil, 200)
	if movements() != 2 || scan("status", 200)["status"] != "rejected" {
		t.Fatal("rejection")
	}
	in["wants_qris"] = true
	in["guest"] = "006bb390-64f6-4a22-9876-e2e235283631"
	scan("submit", 201)
	if inbox()[0].(map[string]any)["wants_qris"] != true {
		t.Fatal("QRIS preference")
	}
	order = e.app("POST", "/scan-requests/"+inbox()[0].(map[string]any)["id"].(string)+"/accept", dev, staff, nil, 200)
	phone := e.connect(dev)
	q := e.app("POST", "/orders/"+order["id"].(string)+"/pay/qris", dev, staff, map[string]any{}, 201)
	if q["qr_string"] == "" || scan("status", 200)["qris"] != q["qr_string"] {
		t.Fatal("missing QR")
	}
	e.webhook(paidIntent("evt-scan", "tx-scan", q["id"].(string), 20000), true)
	phone.ack(phone.delivery(5 * time.Second))
	if status := scan("status", 200); status["kitchen"] != "new" || status["status"] != "paid" || status["qris"] != nil {
		t.Fatal(status)
	}
	in["guest"] = "006bb390-64f6-4a22-9876-e2e235283632"
	scan("submit", 201)
	action = "/scan-requests/" + inbox()[0].(map[string]any)["id"].(string)
	e.call("PUT", base+"/items/"+americano+"/outlets/"+tebet, owner, map[string]any{"price": 21000, "available": true}, 204)
	if errCode(e.app("POST", action+"/accept", dev, staff, nil, 409)) != "menu_changed" {
		t.Fatal("price change")
	}
	if _, err := e.pool.Exec(e.ctx, "update orders.scan_request set created_at=now()-interval '31 minutes' where guest_key=$1", in["guest"]); err != nil {
		t.Fatal(err)
	}
	if len(inbox()) != 0 || scan("status", 200)["status"] != "expired" || movements() != 3 {
		t.Fatal("expiration")
	}
	e.app("POST", action+"/accept", dev, staff, nil, 409)
	e.call("PUT", path, owner, map[string]bool{"enabled": false}, 200)
	scan("menu", 404)
}
