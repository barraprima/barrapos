package e2e

import (
	"github.com/barraprima/barrapos/backend/internal/platform/config"
	"testing"
)

func TestOutletPaymentMethods(t *testing.T) {
	e := setup(t)
	owner := e.signIn("081211112222", "+6281211112222")
	biz := e.call("POST", "/v1/portal/businesses", owner, map[string]string{"name": "Kopi"}, 201)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	outlet := func(name string) string {
		return e.call("POST", base+"/outlets", owner, map[string]string{"name": name}, 201)["id"].(string)
	}
	a, b := outlet("Kemang"), outlet("Tebet")
	dev, staff, _ := e.cashierLogin(owner, base, "Nina", a)
	e.app("POST", "/shifts/open", dev, staff, map[string]any{"opening_cash": 0}, 201)
	sticker := e.opsCall("POST", "/businesses/"+biz+"/static-qrs", map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-SHARED", "scope": "business", "announce_outlet_ids": []string{a}}, 201)["id"].(string)
	save := func(id string, rev int, cash, dynamic bool, stickers map[string]bool, want int) {
		e.call("PUT", base+"/outlets/"+id+"/payment-methods", owner, map[string]any{"revision": rev, "cash": cash, "qris_dynamic": dynamic, "stickers": stickers}, want)
	}
	e.call("POST", base+"/members", owner, map[string]any{"name": "Lina", "email": "lina@kopi.test", "password": "manajer-lina", "role": "outlet_manager", "outlet_ids": []string{b}}, 201)
	_, login := e.auth("/login", map[string]string{"email": "lina@kopi.test", "password": "manajer-lina"})
	manager := login["token"].(string)
	e.call("PUT", base+"/outlets/"+b+"/payment-methods", manager, map[string]any{"revision": 0, "cash": true, "qris_dynamic": false}, 403)
	visible := e.call("GET", base+"/qris", manager, nil, 200)
	if len(visible["stickers"].([]any)) != 0 {
		t.Fatal("unassigned sticker exposed")
	}
	save(a, 0, false, false, nil, 400)
	save(a, 0, true, false, map[string]bool{sticker: false}, 400)
	save(a, 0, true, false, nil, 204)
	save(a, 0, false, true, nil, 409)
	sale := map[string]any{"amount": 12345, "client_request_id": "cash1"}
	e.app("POST", "/cash-sales", dev, staff, sale, 201)
	e.app("POST", "/payment-intents", dev, staff, sale, 409)
	save(b, 0, true, true, map[string]bool{sticker: true}, 204)
	save(a, 1, false, true, map[string]bool{sticker: false}, 204)
	m := e.app("GET", "/me", dev, staff, nil, 200)["payment_methods"].(map[string]any)
	if m["cash"] != false || m["qris_dynamic"] != true {
		t.Fatal(m)
	}
	e.app("POST", "/cash-sales", dev, staff, sale, 201)
	sale["client_request_id"] = "cash2"
	e.app("POST", "/cash-sales", dev, staff, sale, 409)
	e.app("POST", "/payment-intents", dev, staff, sale, 201)
	settings := e.call("GET", base+"/qris", owner, nil, 200)
	if settings["methods"].(map[string]any)[b].(map[string]any)["cash"] != true {
		t.Fatal("other outlet changed")
	}
	targets := settings["stickers"].([]any)[0].(map[string]any)["announce_outlet_ids"].([]any)
	if len(targets) != 1 || targets[0] != b {
		t.Fatal(targets)
	}
}

func TestNoCashlessWithoutQRIS(t *testing.T) {
	e := setup(t, func(c *config.Config) { c.Env = "staging" })
	owner := e.signIn("081211112222", "+6281211112222")
	biz := e.call("POST", "/v1/portal/businesses", owner, map[string]string{"name": "Kopi"}, 201)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	id := e.call("POST", base+"/outlets", owner, map[string]string{"name": "Outlet"}, 201)["id"].(string)
	e.call("PUT", base+"/outlets/"+id+"/payment-methods", owner, map[string]any{"revision": 0, "cash": false, "qris_dynamic": true}, 400)
}
