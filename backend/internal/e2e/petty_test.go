package e2e

import (
	"net/http"
	"testing"
)

// Petty cash moves change the shift's expected cash, never sales, and the
// owner sees them in the portal.
func TestPettyCash(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	dev, staffTok, _ := e.cashierLogin(owner, base, "Rina", tebet)

	move := map[string]any{"direction": "out", "amount": 35000, "category": "supplies", "note": "Es batu", "client_request_id": "p1"}
	e.app(http.MethodPost, "/petty-cash", dev, staffTok, move, http.StatusConflict) // no open shift
	e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 200000}, http.StatusCreated)

	m := e.app(http.MethodPost, "/petty-cash", dev, staffTok, move, http.StatusCreated)
	again := e.app(http.MethodPost, "/petty-cash", dev, staffTok, move, http.StatusCreated)
	if again["id"] != m["id"] {
		t.Fatal("retry recorded a second move")
	}
	e.app(http.MethodPost, "/petty-cash", dev, staffTok, map[string]any{"direction": "in", "amount": 50000, "category": "float_topup", "client_request_id": "p2"}, http.StatusCreated)
	e.app(http.MethodPost, "/petty-cash", dev, staffTok, map[string]any{"direction": "out", "amount": 1, "category": "judi", "client_request_id": "p3"}, http.StatusBadRequest)
	e.app(http.MethodPost, "/cash-sales", dev, staffTok, map[string]any{"amount": 20000, "client_request_id": "s1"}, http.StatusCreated)

	sh := e.app(http.MethodGet, "/shifts/current", dev, staffTok, nil, http.StatusOK)
	if sh["petty_in"].(float64) != 50000 || sh["petty_out"].(float64) != 35000 || sh["cash_sales"].(float64) != 20000 || sh["expected_cash"].(float64) != 235000 {
		t.Fatalf("shift %v", sh)
	}
	list := e.app(http.MethodGet, "/petty-cash", dev, staffTok, nil, http.StatusOK)["items"].([]any)
	if len(list) != 2 {
		t.Fatalf("shift moves %v", list)
	}
	closed := e.app(http.MethodPost, "/shifts/close", dev, staffTok, map[string]any{"counted_cash": 235000}, http.StatusOK)
	if closed["variance"].(float64) != 0 {
		t.Fatalf("close %v", closed)
	}

	portal := e.call(http.MethodGet, base+"/petty-cash?outlet_id="+tebet, owner, nil, http.StatusOK)["items"].([]any)
	if len(portal) != 2 {
		t.Fatalf("portal petty %v", portal)
	}
	shifts := e.call(http.MethodGet, base+"/shifts", owner, nil, http.StatusOK)["shifts"].([]any)
	if s0 := shifts[0].(map[string]any); s0["expected_cash"].(float64) != 235000 || s0["petty_out"].(float64) != 35000 {
		t.Fatalf("portal shift %v", s0)
	}
}
