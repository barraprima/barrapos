package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func (e *env) auth(path string, in any) (int, map[string]any) {
	e.t.Helper()
	b, _ := json.Marshal(in)
	resp, err := http.Post(e.api.URL+"/v1/auth"+path, "application/json", bytes.NewReader(b))
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestOwnerEmailLogin(t *testing.T) {
	e := setup(t)

	code, out := e.auth("/signup", map[string]string{"name": "Sari", "email": "Sari@Kopi.id", "password": "pendek"})
	if code != http.StatusBadRequest {
		t.Fatalf("short password: %d %v", code, out)
	}
	code, out = e.auth("/signup", map[string]string{"name": "Sari", "email": "Sari@Kopi.id", "password": "rahasia-sari"})
	if code != http.StatusCreated || out["token"] == "" || out["email"] != "sari@kopi.id" {
		t.Fatalf("signup: %d %v", code, out)
	}
	if code, _ := e.auth("/signup", map[string]string{"email": "sari@kopi.id", "password": "rahasia-sari"}); code != http.StatusConflict {
		t.Fatalf("duplicate signup: %d", code)
	}

	code, out = e.auth("/login", map[string]string{"email": "SARI@kopi.id", "password": "rahasia-sari"})
	if code != http.StatusOK {
		t.Fatalf("login: %d %v", code, out)
	}
	owner := out["token"].(string)
	me := e.call(http.MethodGet, "/v1/portal/me", owner, nil, http.StatusOK)
	if me["email"] != "sari@kopi.id" || me["name"] != "Sari" {
		t.Fatalf("me %v", me)
	}

	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Sari"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)

	t.Run("owner adds an outlet manager by email with a password", func(t *testing.T) {
		e.call(http.MethodPost, base+"/members", owner, map[string]any{"email": "manajer@kopi.id", "role": "outlet_manager", "outlet_ids": []string{tebet}}, http.StatusBadRequest)
		e.call(http.MethodPost, base+"/members", owner, map[string]any{"email": "manajer@kopi.id", "password": "manajer-123", "role": "outlet_manager", "outlet_ids": []string{tebet}}, http.StatusCreated)
		_, out := e.auth("/login", map[string]string{"email": "manajer@kopi.id", "password": "manajer-123"})
		mgr := out["token"].(string)
		outlets := e.call(http.MethodGet, base+"/outlets", mgr, nil, http.StatusOK)["outlets"].([]any)
		if len(outlets) != 1 {
			t.Fatalf("manager sees %d outlets", len(outlets))
		}
	})

	t.Run("changing the password ends other sessions", func(t *testing.T) {
		_, other := e.auth("/login", map[string]string{"email": "sari@kopi.id", "password": "rahasia-sari"})
		e.call(http.MethodPost, "/v1/portal/password", owner, map[string]string{"current_password": "salah", "new_password": "baru-sekali"}, http.StatusUnauthorized)
		e.call(http.MethodPost, "/v1/portal/password", owner, map[string]string{"current_password": "rahasia-sari", "new_password": "baru-sekali"}, http.StatusNoContent)
		e.call(http.MethodGet, "/v1/portal/me", other["token"].(string), nil, http.StatusUnauthorized)
		e.call(http.MethodGet, "/v1/portal/me", owner, nil, http.StatusOK)
		if code, _ := e.auth("/login", map[string]string{"email": "sari@kopi.id", "password": "baru-sekali"}); code != http.StatusOK {
			t.Fatalf("new password login: %d", code)
		}
	})

	t.Run("five wrong passwords lock the email", func(t *testing.T) {
		for i := 0; i < 5; i++ {
			e.auth("/login", map[string]string{"email": "sari@kopi.id", "password": "nope-nope"})
		}
		if code, _ := e.auth("/login", map[string]string{"email": "sari@kopi.id", "password": "baru-sekali"}); code != http.StatusTooManyRequests {
			t.Fatalf("after 5 failures: %d", code)
		}
	})
}
