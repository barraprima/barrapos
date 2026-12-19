package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

// login posts to the public app login and returns status and body.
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

func TestCashierEmailLogin(t *testing.T) {
	e := setup(t)
	owner := e.signIn("081277778888", "+6281277778888")
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	kemang := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Kemang"}, http.StatusCreated)["id"].(string)

	rina := e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "Rina", "email": "Rina@Example.com ", "password": "rahasia123", "outlet_ids": []string{tebet}}, http.StatusCreated)
	if rina["email"] != "rina@example.com" {
		t.Fatalf("email stored as %v", rina["email"])
	}
	e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "Dobel", "email": "rina@example.com", "password": "rahasia123", "outlet_ids": []string{tebet}}, http.StatusConflict)
	e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "Pendek", "email": "p@example.com", "password": "123", "outlet_ids": []string{tebet}}, http.StatusBadRequest)
	budi := e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "Budi", "email": "budi@example.com", "password": "rahasia456", "outlet_ids": []string{tebet, kemang}}, http.StatusCreated)["id"].(string)

	var deviceID, refresh, staffTok string
	t.Run("cashier logs in on a new phone and can open a shift", func(t *testing.T) {
		code, out := e.login(map[string]any{"email": "rina@example.com", "password": "wrong-pass", "install_id": "inst-A"})
		if code != http.StatusUnauthorized || errCode(out) != "invalid_login" {
			t.Fatalf("wrong password: %d %v", code, out)
		}
		code, out = e.login(map[string]any{"email": "RINA@example.com", "password": "rahasia123", "install_id": "inst-A", "device_name": "HP Rina"})
		if code != http.StatusOK || out["outlet_id"] != tebet || out["refresh_token"] == "" || out["staff_token"] == "" {
			t.Fatalf("login: %d %v", code, out)
		}
		deviceID, refresh, staffTok = out["device_id"].(string), out["refresh_token"].(string), out["staff_token"].(string)
		dev := e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": refresh}, http.StatusOK)["access_token"].(string)
		if me := e.app(http.MethodGet, "/me", dev, "", nil, http.StatusOK); me["outlet_name"] != "Tebet" || me["device_name"] != "HP Rina" {
			t.Fatalf("me %v", me)
		}
		e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 100000}, http.StatusCreated)
	})

	t.Run("logging in again on the same phone reuses its device", func(t *testing.T) {
		_, out := e.login(map[string]any{"email": "rina@example.com", "password": "rahasia123", "install_id": "inst-A"})
		if out["device_id"] != deviceID {
			t.Fatalf("device %v, want %s", out["device_id"], deviceID)
		}
		// The previous refresh token was rotated.
		e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": refresh}, http.StatusUnauthorized)
		refresh = out["refresh_token"].(string)
	})

	t.Run("a cashier at two outlets picks one", func(t *testing.T) {
		code, out := e.login(map[string]any{"email": "budi@example.com", "password": "rahasia456", "install_id": "inst-B"})
		if code != http.StatusConflict || errCode(out) != "choose_outlet" || len(out["error"].(map[string]any)["outlets"].([]any)) != 2 {
			t.Fatalf("two outlets: %d %v", code, out)
		}
		_, out = e.login(map[string]any{"email": "budi@example.com", "password": "rahasia456", "install_id": "inst-B", "outlet_id": kemang})
		if out["outlet_id"] != kemang {
			t.Fatalf("login at Kemang: %v", out)
		}
		first := out["refresh_token"].(string)
		firstDev := e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": first}, http.StatusOK)["access_token"].(string)
		e.app(http.MethodPost, "/shifts/open", firstDev, out["staff_token"].(string), map[string]any{"opening_cash": 50000}, http.StatusCreated)
		// Same phone moves to Tebet: the Kemang device is retired.
		_, out = e.login(map[string]any{"email": "budi@example.com", "password": "rahasia456", "install_id": "inst-B", "outlet_id": tebet})
		if out["outlet_id"] != tebet {
			t.Fatalf("login at Tebet: %v", out)
		}
		e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": first}, http.StatusUnauthorized)
		// The Kemang shift on the retired phone was closed, not left open.
		for _, x := range e.call(http.MethodGet, base+"/shifts?outlet_id="+kemang, owner, nil, http.StatusOK)["shifts"].([]any) {
			sh := x.(map[string]any)
			if sh["closed_at"] == nil || sh["variance_reason"] != "HP dilepas, kas belum dihitung" || sh["expected_cash"].(float64) != 50000 {
				t.Fatalf("shift on moved phone: %v", sh)
			}
		}
		code, _ = e.login(map[string]any{"email": "budi@example.com", "password": "rahasia456", "install_id": "inst-B", "outlet_id": "out_not_his"})
		if code != http.StatusForbidden {
			t.Fatalf("foreign outlet: %d", code)
		}
	})

	t.Run("owner changes the password: old session ends, new password works", func(t *testing.T) {
		_, out := e.login(map[string]any{"email": "rina@example.com", "password": "rahasia123", "install_id": "inst-A"})
		staffTok, refresh = out["staff_token"].(string), out["refresh_token"].(string)
		dev := e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": refresh}, http.StatusOK)["access_token"].(string)
		e.call(http.MethodPatch, base+"/staff/"+rina["id"].(string), owner, map[string]string{"password": "baru-sekali"}, http.StatusNoContent)
		e.app(http.MethodPost, "/cash-sales", dev, staffTok, map[string]any{"amount": 5000, "client_request_id": "x1"}, http.StatusUnauthorized)
		if code, _ := e.login(map[string]any{"email": "rina@example.com", "password": "rahasia123", "install_id": "inst-A"}); code != http.StatusUnauthorized {
			t.Fatalf("old password still works: %d", code)
		}
		if code, _ := e.login(map[string]any{"email": "rina@example.com", "password": "baru-sekali", "install_id": "inst-A"}); code != http.StatusOK {
			t.Fatalf("new password: %d", code)
		}
	})

	t.Run("deactivated cashier cannot log in", func(t *testing.T) {
		e.call(http.MethodPatch, base+"/staff/"+budi, owner, map[string]any{"active": false}, http.StatusNoContent)
		if code, _ := e.login(map[string]any{"email": "budi@example.com", "password": "rahasia456", "install_id": "inst-B", "outlet_id": tebet}); code != http.StatusUnauthorized {
			t.Fatalf("inactive login: %d", code)
		}
	})

	t.Run("five wrong passwords lock the login", func(t *testing.T) {
		for i := 0; i < 5; i++ {
			e.login(map[string]any{"email": "rina@example.com", "password": "nope-nope", "install_id": "inst-A"})
		}
		code, out := e.login(map[string]any{"email": "rina@example.com", "password": "baru-sekali", "install_id": "inst-A"})
		if code != http.StatusTooManyRequests || errCode(out) != "login_locked" {
			t.Fatalf("after 5 failures: %d %v", code, out)
		}
	})
}
