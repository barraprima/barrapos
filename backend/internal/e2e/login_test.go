package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

// login posts to the POS app login and returns status and body.
func (e *env) login(in map[string]any) (int, map[string]any) {
	e.t.Helper()
	b, _ := json.Marshal(in)
	resp, err := http.Post(e.api.URL+"/v1/app/login", "application/json", bytes.NewReader(b))
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func errCode(m map[string]any) string {
	if e, ok := m["error"].(map[string]any); ok {
		s, _ := e["code"].(string)
		return s
	}
	return ""
}

// One account per person, roles decide where they may go: cashiers use
// the POS only; owners and managers use the POS and the portal.
func TestAccountsAndRoles(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Sari"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	kemang := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Kemang"}, http.StatusCreated)["id"].(string)

	rina := e.addCashier(owner, base, "Rina", "Rina@Kopi.test", tebet)
	if rina["email"] != "rina@kopi.test" || rina["role"] != "cashier" {
		t.Fatalf("cashier member %v", rina)
	}

	t.Run("cashier: POS yes, portal never", func(t *testing.T) {
		code, out := e.auth("/login", map[string]string{"email": "rina@kopi.test", "password": "kasir-Rina"})
		if code != http.StatusOK {
			t.Fatalf("cashier credentials: %d %v", code, out)
		}
		cashierPortal := out["token"].(string)
		me := e.call(http.MethodGet, "/v1/portal/me", cashierPortal, nil, http.StatusOK)
		if ms := me["memberships"].([]any); len(ms) != 1 || ms[0].(map[string]any)["role"] != "cashier" {
			t.Fatalf("me %v", me)
		}
		req, _ := http.NewRequest(http.MethodGet, e.api.URL+base+"/transactions", nil)
		req.Header.Set("Authorization", "Bearer "+cashierPortal)
		resp, _ := http.DefaultClient.Do(req)
		var body map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden || errCode(body) != "pos_only" {
			t.Fatalf("cashier on portal: %d %v", resp.StatusCode, body)
		}
		dev, staffTok, _ := e.posLogin("rina@kopi.test", "kasir-Rina", "inst-rina")
		e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 0}, http.StatusCreated)
	})

	t.Run("owner uses the POS too and picks an outlet", func(t *testing.T) {
		code, out := e.login(map[string]any{"email": "sari@kopi.test", "password": "pemilik-sari", "install_id": "inst-sari"})
		if code != http.StatusConflict || errCode(out) != "choose_outlet" {
			t.Fatalf("owner with two outlets: %d %v", code, out)
		}
		outlets := out["error"].(map[string]any)["outlets"].([]any)
		if len(outlets) != 2 || outlets[0].(map[string]any)["name"] == "" {
			t.Fatalf("choices %v", outlets)
		}
		code, out = e.login(map[string]any{"email": "sari@kopi.test", "password": "pemilik-sari", "install_id": "inst-sari", "outlet_id": kemang})
		if code != http.StatusOK || out["outlet_id"] != kemang || out["name"] != "Sari" {
			t.Fatalf("owner POS login: %d %v", code, out)
		}
	})

	var mgr string
	t.Run("outlet manager adds cashiers for their outlet only", func(t *testing.T) {
		e.call(http.MethodPost, base+"/members", owner, map[string]any{"name": "Mira", "email": "mira@kopi.test", "password": "manajer-mira", "role": "outlet_manager", "outlet_ids": []string{tebet}}, http.StatusCreated)
		_, out := e.auth("/login", map[string]string{"email": "mira@kopi.test", "password": "manajer-mira"})
		mgr = out["token"].(string)
		e.call(http.MethodPost, base+"/members", mgr, map[string]any{"name": "Kemi", "email": "kemi@kopi.test", "password": "kasir-kemi", "role": "cashier", "outlet_ids": []string{kemang}}, http.StatusBadRequest)
		e.call(http.MethodPost, base+"/members", mgr, map[string]any{"name": "Admin2", "email": "a2@kopi.test", "password": "admin-dua", "role": "admin"}, http.StatusForbidden)
		e.addCashier(mgr, base, "Tono", "tono@kopi.test", tebet)
		ms := e.call(http.MethodGet, base+"/members", mgr, nil, http.StatusOK)["members"].([]any)
		for _, m := range ms {
			if m.(map[string]any)["role"] != "cashier" {
				t.Fatalf("manager sees non-cashier %v", m)
			}
		}
		if len(ms) != 2 { // Rina and Tono
			t.Fatalf("manager sees %d members", len(ms))
		}
		// The manager can sell on the POS at their outlet too.
		e.posLogin("mira@kopi.test", "manajer-mira", "inst-mira")
	})

	t.Run("password reset and disabling end the POS session", func(t *testing.T) {
		dev, staffTok, _ := e.posLogin("tono@kopi.test", "kasir-Tono", "inst-tono")
		var tono string
		for _, m := range e.call(http.MethodGet, base+"/members", owner, nil, http.StatusOK)["members"].([]any) {
			if m.(map[string]any)["email"] == "tono@kopi.test" {
				tono = m.(map[string]any)["id"].(string)
			}
		}
		e.call(http.MethodPatch, base+"/members/"+tono, mgr, map[string]any{"password": "baru-tono-1"}, http.StatusNoContent)
		e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 0}, http.StatusUnauthorized)
		dev, staffTok, _ = e.posLogin("tono@kopi.test", "baru-tono-1", "inst-tono")
		e.call(http.MethodPatch, base+"/members/"+tono, owner, map[string]any{"disabled": true}, http.StatusNoContent)
		e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 0}, http.StatusUnauthorized)
		if code, out := e.login(map[string]any{"email": "tono@kopi.test", "password": "baru-tono-1", "install_id": "inst-tono"}); code != http.StatusForbidden {
			t.Fatalf("disabled cashier POS login: %d %v", code, out)
		}
	})

	t.Run("an account shared with another business cannot be reset here", func(t *testing.T) {
		_, out := e.auth("/signup", map[string]string{"name": "Lain", "email": "lain@kopi.test", "password": "pemilik-lain"})
		other := out["token"].(string)
		biz2 := e.call(http.MethodPost, "/v1/portal/businesses", other, map[string]string{"name": "Usaha Lain"}, http.StatusCreated)["id"].(string)
		o2 := e.call(http.MethodPost, "/v1/portal/businesses/"+biz2+"/outlets", other, map[string]string{"name": "Pusat"}, http.StatusCreated)["id"].(string)
		// Rina also works at the other business (same account).
		m := e.call(http.MethodPost, "/v1/portal/businesses/"+biz2+"/members", other, map[string]any{"email": "rina@kopi.test", "role": "cashier", "outlet_ids": []string{o2}}, http.StatusCreated)
		e.call(http.MethodPatch, "/v1/portal/businesses/"+biz2+"/members/"+m["id"].(string), other, map[string]any{"password": "dirampas-1"}, http.StatusForbidden)
		code, out := e.login(map[string]any{"email": "rina@kopi.test", "password": "kasir-Rina", "install_id": "inst-rina2"})
		if code != http.StatusConflict || len(out["error"].(map[string]any)["outlets"].([]any)) != 2 {
			t.Fatalf("Rina at two businesses: %d %v", code, out)
		}
	})

	t.Run("five wrong passwords lock the email on POS and portal", func(t *testing.T) {
		for i := 0; i < 5; i++ {
			e.login(map[string]any{"email": "rina@kopi.test", "password": "salah-salah", "install_id": "inst-rina"})
		}
		if code, _ := e.auth("/login", map[string]string{"email": "rina@kopi.test", "password": "kasir-Rina"}); code != http.StatusTooManyRequests {
			t.Fatalf("portal after 5 POS failures: %d", code)
		}
	})
}

func TestPhoneMovesOutlet(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "sari@kopi.test", "password": "pemilik-sari"})
	owner := out["token"].(string)
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Sari"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	kemang := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Kemang"}, http.StatusCreated)["id"].(string)
	e.addCashier(owner, base, "Budi", "budi@kopi.test", tebet, kemang)

	_, out = e.login(map[string]any{"email": "budi@kopi.test", "password": "kasir-Budi", "install_id": "inst-B", "outlet_id": kemang})
	first := out["refresh_token"].(string)
	dev := e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": first}, http.StatusOK)["access_token"].(string)
	e.app(http.MethodPost, "/shifts/open", dev, out["staff_token"].(string), map[string]any{"opening_cash": 50000}, http.StatusCreated)

	_, again := e.login(map[string]any{"email": "budi@kopi.test", "password": "kasir-Budi", "install_id": "inst-B", "outlet_id": kemang})
	if again["device_id"] != out["device_id"] {
		t.Fatalf("same phone, same outlet: new device %v", again["device_id"])
	}
	e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": first}, http.StatusUnauthorized) // rotated

	_, out = e.login(map[string]any{"email": "budi@kopi.test", "password": "kasir-Budi", "install_id": "inst-B", "outlet_id": tebet})
	if out["outlet_id"] != tebet {
		t.Fatalf("login at Tebet: %v", out)
	}
	e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": again["refresh_token"].(string)}, http.StatusUnauthorized)
	for _, x := range e.call(http.MethodGet, base+"/shifts?outlet_id="+kemang, owner, nil, http.StatusOK)["shifts"].([]any) {
		sh := x.(map[string]any)
		if sh["closed_at"] == nil || sh["variance_reason"] != "HP dilepas, kas belum dihitung" || sh["expected_cash"].(float64) != 50000 {
			t.Fatalf("shift on moved phone: %v", sh)
		}
	}
}
