package e2e

import (
	"net/http"
	"testing"
)

// PIN switching on a phone already set up for the outlet.
func TestPINSwitching(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	kemang := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Kemang"}, http.StatusCreated)["id"].(string)

	// The owner logs in on the phone (email + password) and creates a PIN.
	code, login := e.login(map[string]any{"email": "sari@kopi.test", "password": "pemilik-sari", "install_id": "inst-1", "outlet_id": tebet})
	if code != http.StatusOK || login["has_pin"] != false || login["role"] != "owner" {
		t.Fatalf("owner POS login %d %v", code, login)
	}
	dev := e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": login["refresh_token"].(string)}, http.StatusOK)["access_token"].(string)
	ownerStaff := login["staff_token"].(string)
	e.app(http.MethodPut, "/me/pin", dev, ownerStaff, map[string]any{"pin": "12a4"}, http.StatusBadRequest)
	e.app(http.MethodPut, "/me/pin", dev, ownerStaff, map[string]any{"pin": "1357"}, http.StatusNoContent)
	e.app(http.MethodPost, "/shifts/open", dev, ownerStaff, map[string]any{"opening_cash": 100000}, http.StatusCreated)

	// Tambah kasir in the app: a name and a PIN, no email.
	dewi := e.call(http.MethodPost, base+"/members", owner, map[string]any{"name": "Dewi", "pin": "2468", "role": "cashier", "outlet_ids": []string{tebet}}, http.StatusCreated)
	e.call(http.MethodPost, base+"/members", owner, map[string]any{"name": "Adi", "pin": "2468", "role": "admin"}, http.StatusBadRequest)
	e.call(http.MethodPost, base+"/members", owner, map[string]any{"name": "Joko", "pin": "1111", "role": "cashier", "outlet_ids": []string{kemang}}, http.StatusCreated)
	e.addCashier(owner, base, "Rina", "rina@kopi.test", tebet) // no PIN yet

	people := e.app(http.MethodGet, "/people", dev, "", nil, http.StatusOK)["people"].([]any)
	byName := map[string]map[string]any{}
	for _, p := range people {
		pm := p.(map[string]any)
		byName[pm["name"].(string)] = pm
	}
	if len(people) != 3 || byName["Joko"] != nil || byName["Sari"]["has_pin"] != true || byName["Rina"]["has_pin"] != false {
		t.Fatalf("people at Tebet %v", people)
	}
	dewiID := byName["Dewi"]["user_id"].(string)

	t.Run("PIN switches the person; the shift stays open", func(t *testing.T) {
		r := e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": dewiID, "pin": "2468"}, http.StatusOK)
		if r["name"] != "Dewi" || r["role"] != "cashier" {
			t.Fatalf("pin login %v", r)
		}
		e.app(http.MethodGet, "/petty-cash", dev, ownerStaff, nil, http.StatusUnauthorized) // owner's session ended
		sh := e.app(http.MethodGet, "/shifts/current", dev, "", nil, http.StatusOK)
		if sh["opening_cash"].(float64) != 100000 {
			t.Fatalf("shift %v", sh)
		}
		e.app(http.MethodPost, "/cash-sales", dev, r["staff_token"].(string), map[string]any{"amount": 15000, "client_request_id": "d1"}, http.StatusCreated)
	})

	t.Run("no PIN, other outlet", func(t *testing.T) {
		e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": byName["Rina"]["user_id"], "pin": "1234"}, http.StatusConflict)
	})

	t.Run("five wrong PINs lock the phone", func(t *testing.T) {
		for i := 0; i < 4; i++ {
			e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": dewiID, "pin": "0000"}, http.StatusUnauthorized)
		}
		e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": dewiID, "pin": "0000"}, http.StatusTooManyRequests)
		e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": dewiID, "pin": "2468"}, http.StatusTooManyRequests)
		_, _ = e.pool.Exec(e.ctx, `delete from staff.pin_lock`)
	})

	t.Run("owner resets a PIN in the portal", func(t *testing.T) {
		e.call(http.MethodPatch, base+"/members/"+dewi["id"].(string), owner, map[string]any{"pin": "9999"}, http.StatusNoContent)
		e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": dewiID, "pin": "2468"}, http.StatusUnauthorized)
		e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": dewiID, "pin": "9999"}, http.StatusOK)
	})

	t.Run("Ringkasan: owners and managers only", func(t *testing.T) {
		d := e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": dewiID, "pin": "9999"}, http.StatusOK)
		e.app(http.MethodGet, "/summary/today", dev, d["staff_token"].(string), nil, http.StatusForbidden)
		o := e.app(http.MethodPost, "/pin-login", dev, "", map[string]any{"user_id": byName["Sari"]["user_id"], "pin": "1357"}, http.StatusOK)
		sum := e.app(http.MethodGet, "/summary/today", dev, o["staff_token"].(string), nil, http.StatusOK)
		days := sum["days"].([]any)
		if sum["gross"].(float64) != 15000 || sum["count"].(float64) != 1 || len(days) != 7 || days[6].(map[string]any)["gross"].(float64) != 15000 {
			t.Fatalf("summary %v", sum)
		}
	})
}
