package e2e

import (
	"net/http"
	"testing"
)

// The kitchen screen is a device in kitchen mode: tickets arrive when an
// open bill is saved, when items are added, and when a pay-first order is
// paid. Custom amounts never reach the kitchen.
func TestKitchenScreen(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	e.call(http.MethodPost, base+"/outlets/"+tebet+"/pro-trial", owner, nil, http.StatusOK)
	nasi := e.call(http.MethodPost, base+"/items", owner, map[string]any{"name": "Nasi Goreng", "base_price": 30000}, http.StatusCreated)["id"].(string)

	// The owner signs in on the POS and creates a kitchen pairing code.
	code, login := e.login(map[string]any{"email": "sari@kopi.test", "password": "pemilik-sari", "install_id": "pos-1", "outlet_id": tebet})
	if code != http.StatusOK {
		t.Fatalf("owner login %d %v", code, login)
	}
	pos := e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": login["refresh_token"].(string)}, http.StatusOK)["access_token"].(string)
	ownerStaff := login["staff_token"].(string)
	e.app(http.MethodPost, "/shifts/open", pos, ownerStaff, map[string]any{"opening_cash": 0}, http.StatusCreated)
	pairing := e.app(http.MethodPost, "/kitchen/pairing-codes", pos, ownerStaff, nil, http.StatusCreated)
	if pairing["mode"] != "kitchen" {
		t.Fatalf("pairing %v", pairing)
	}
	rt := e.call(http.MethodPost, "/v1/app/pair", "", map[string]string{"code": pairing["code"].(string), "name": "Dapur"}, http.StatusCreated)["refresh_token"].(string)
	kitchen := e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": rt}, http.StatusOK)["access_token"].(string)

	// A kitchen screen cannot sign people in or see money.
	e.app(http.MethodGet, "/people", kitchen, "", nil, http.StatusForbidden)
	e.app(http.MethodGet, "/feed", kitchen, "", nil, http.StatusForbidden)
	if me := e.app(http.MethodGet, "/me", kitchen, "", nil, http.StatusOK); me["mode"] != "kitchen" {
		t.Fatalf("me %v", me)
	}
	e.app(http.MethodGet, "/kitchen/tickets", pos, "", nil, http.StatusForbidden)

	tickets := func() []any {
		return e.app(http.MethodGet, "/kitchen/tickets", kitchen, "", nil, http.StatusOK)["tickets"].([]any)
	}

	// Pay first: nothing until paid.
	o := e.app(http.MethodPost, "/orders", pos, ownerStaff, map[string]any{"client_request_id": "k1", "type": "take_away",
		"lines": []map[string]any{{"item_id": nasi, "qty": 2, "note": "pedas"}}}, http.StatusCreated)
	if len(tickets()) != 0 {
		t.Fatal("unpaid pay-first order reached the kitchen")
	}
	e.app(http.MethodPost, "/orders/"+o["id"].(string)+"/pay/cash", pos, ownerStaff, map[string]any{"tendered": 60000, "client_request_id": "kp1"}, http.StatusOK)
	ts := tickets()
	if len(ts) != 1 || ts[0].(map[string]any)["lines"].([]any)[0].(map[string]any)["note"] != "pedas" {
		t.Fatalf("after pay %v", ts)
	}

	// Open bill: sent at once; custom amounts stay out; added items are a new ticket.
	bill := e.app(http.MethodPost, "/orders", pos, ownerStaff, map[string]any{"client_request_id": "k2", "table_label": "Meja 2", "send_to_kitchen": true,
		"lines": []map[string]any{{"item_id": nasi, "qty": 1}, {"name": "Titipan", "amount": 5000}}}, http.StatusCreated)
	e.app(http.MethodPost, "/orders", pos, ownerStaff, map[string]any{"client_request_id": "k3", "send_to_kitchen": true,
		"lines": []map[string]any{{"name": "Rokok", "amount": 30000}}}, http.StatusCreated)
	e.app(http.MethodPost, "/orders/"+bill["id"].(string)+"/lines", pos, ownerStaff, map[string]any{"client_request_id": "k4",
		"lines": []map[string]any{{"item_id": nasi, "qty": 1}}}, http.StatusOK)
	ts = tickets()
	if len(ts) != 3 || len(ts[1].(map[string]any)["lines"].([]any)) != 1 || ts[2].(map[string]any)["batch"].(float64) != 2 {
		t.Fatalf("tickets %v", ts)
	}

	// Status moves one step at a time; one step back undoes.
	path := "/kitchen/tickets/" + bill["id"].(string) + "/1/status"
	e.app(http.MethodPost, path, kitchen, "", map[string]any{"status": "ready"}, http.StatusConflict)
	e.app(http.MethodPost, path, kitchen, "", map[string]any{"status": "cooking"}, http.StatusOK)
	e.app(http.MethodPost, path, kitchen, "", map[string]any{"status": "ready"}, http.StatusOK)
	got := e.app(http.MethodGet, "/orders/"+bill["id"].(string), pos, "", nil, http.StatusOK)
	if got["batches"].([]any)[0].(map[string]any)["status"] != "ready" {
		t.Fatalf("cashier sees %v", got["batches"])
	}
	e.app(http.MethodPost, path, kitchen, "", map[string]any{"status": "served"}, http.StatusOK)
	e.app(http.MethodPost, path, kitchen, "", map[string]any{"status": "ready"}, http.StatusOK) // undo
	e.app(http.MethodPost, path, kitchen, "", map[string]any{"status": "served"}, http.StatusOK)
}

// Owners manage products and tables from the app; cashiers cannot.
func TestManageFromApp(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	code, login := e.login(map[string]any{"email": "sari@kopi.test", "password": "pemilik-sari", "install_id": "pos-1", "outlet_id": tebet})
	if code != http.StatusOK {
		t.Fatalf("login %d", code)
	}
	pos := e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": login["refresh_token"].(string)}, http.StatusOK)["access_token"].(string)
	staffTok := login["staff_token"].(string)

	cat := e.app(http.MethodPost, "/manage/categories", pos, staffTok, map[string]any{"name": "Kopi", "sort": 1}, http.StatusCreated)["id"].(string)
	item := e.app(http.MethodPost, "/manage/items", pos, staffTok, map[string]any{"category_id": cat, "name": "Americano", "base_price": 20000}, http.StatusCreated)["id"].(string)
	e.app(http.MethodPut, "/manage/items/"+item, pos, staffTok, map[string]any{"category_id": cat, "name": "Americano", "base_price": 21000}, http.StatusNoContent)
	m := e.app(http.MethodGet, "/manage/menu?outlet_id="+tebet, pos, staffTok, nil, http.StatusOK)
	if it := m["items"].([]any)[0].(map[string]any); it["base_price"].(float64) != 21000 {
		t.Fatalf("menu %v", m)
	}
	e.app(http.MethodPut, "/manage/outlets/"+tebet+"/tables", pos, staffTok, map[string]any{"labels": []string{"Meja 1"}}, http.StatusOK)

	rinaDev, rina, _ := e.cashierLogin(owner, base, "Rina", tebet)
	e.app(http.MethodPost, "/manage/items", rinaDev, rina, map[string]any{"name": "X", "base_price": 1}, http.StatusForbidden)
}
