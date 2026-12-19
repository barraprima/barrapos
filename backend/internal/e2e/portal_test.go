package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
)

type captureOTP struct {
	mu    sync.Mutex
	codes map[string]string
}

func (c *captureOTP) SendOTP(_ context.Context, phone, code string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.codes[phone] = code
	return nil
}

func (c *captureOTP) code(phone string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.codes[phone]
}

// call sends a JSON request with an optional session token.
func (e *env) call(method, path, token string, in any, want int) map[string]any {
	e.t.Helper()
	var body *bytes.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	} else {
		body = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, e.api.URL+path, body)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return e.do(req, want)
}

// signIn runs the OTP flow and returns a session token.
func (e *env) signIn(phone, e164 string) string {
	e.t.Helper()
	e.call(http.MethodPost, "/v1/auth/otp", "", map[string]string{"phone": phone}, http.StatusAccepted)
	out := e.call(http.MethodPost, "/v1/auth/verify", "", map[string]string{"phone": phone, "code": e.otp.code(e164)}, http.StatusOK)
	return out["token"].(string)
}

func ids(list any) []string {
	var out []string
	for _, x := range list.([]any) {
		out = append(out, x.(map[string]any)["id"].(string))
	}
	return out
}

func TestPortalAccessScope(t *testing.T) {
	e := setup(t)

	t.Run("OTP sign-in, wrong codes lock the code, resend is rate limited", func(t *testing.T) {
		e.call(http.MethodPost, "/v1/auth/otp", "", map[string]string{"phone": "0811 1111 1111"}, http.StatusAccepted)
		e.call(http.MethodPost, "/v1/auth/otp", "", map[string]string{"phone": "0811 1111 1111"}, http.StatusTooManyRequests)
		good := e.otp.code("+6281111111111")
		for i := 0; i < 5; i++ {
			e.call(http.MethodPost, "/v1/auth/verify", "", map[string]string{"phone": "+6281111111111", "code": "000000x"}, http.StatusUnauthorized)
		}
		e.call(http.MethodPost, "/v1/auth/verify", "", map[string]string{"phone": "+6281111111111", "code": good}, http.StatusUnauthorized)
		e.call(http.MethodPost, "/v1/auth/otp", "", map[string]string{"phone": "bad"}, http.StatusBadRequest)
	})

	owner := e.signIn("0812-3456-7890", "+6281234567890")
	me := e.call(http.MethodGet, "/v1/portal/me", owner, nil, http.StatusOK)
	if len(me["memberships"].([]any)) != 0 {
		t.Fatalf("new user should have no memberships: %v", me)
	}
	e.call(http.MethodGet, "/v1/portal/me", "", nil, http.StatusUnauthorized)

	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	me = e.call(http.MethodGet, "/v1/portal/me", owner, nil, http.StatusOK)
	if role := me["memberships"].([]any)[0].(map[string]any)["role"]; role != "owner" {
		t.Fatalf("creator role = %v, want owner", role)
	}

	jaksel := e.call(http.MethodPost, base+"/groups", owner, map[string]string{"name": "Jakarta Selatan"}, http.StatusCreated)["id"].(string)
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet", "group_id": jaksel}, http.StatusCreated)["id"].(string)
	kemang := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Kemang", "group_id": jaksel}, http.StatusCreated)["id"].(string)
	bandung := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Bandung", "settlement_mode": "own_account"}, http.StatusCreated)["id"].(string)

	e.call(http.MethodPost, base+"/members", owner, map[string]any{"phone": "081300000001", "role": "area_manager", "group_ids": []string{jaksel}}, http.StatusCreated)
	e.call(http.MethodPost, base+"/members", owner, map[string]any{"phone": "081300000002", "role": "outlet_manager", "outlet_ids": []string{bandung}}, http.StatusCreated)
	e.call(http.MethodPost, base+"/members", owner, map[string]any{"phone": "081300000002", "role": "admin"}, http.StatusConflict)
	e.call(http.MethodPost, base+"/members", owner, map[string]any{"phone": "081300000003", "role": "outlet_manager", "outlet_ids": []string{"out_nope"}}, http.StatusBadRequest)

	area := e.signIn("081300000001", "+6281300000001")
	outletMgr := e.signIn("081300000002", "+6281300000002")

	t.Run("area manager sees only outlets in their groups", func(t *testing.T) {
		got := ids(e.call(http.MethodGet, base+"/outlets", area, nil, http.StatusOK)["outlets"])
		if len(got) != 2 || !(contains(got, tebet) && contains(got, kemang)) {
			t.Fatalf("area manager outlets = %v", got)
		}
		e.call(http.MethodPost, base+"/outlets/"+tebet+"/pairing-codes", area, map[string]string{}, http.StatusCreated)
		e.call(http.MethodPost, base+"/outlets/"+bandung+"/pairing-codes", area, map[string]string{}, http.StatusForbidden)
		e.call(http.MethodPost, base+"/outlets", area, map[string]string{"name": "X"}, http.StatusForbidden)
		// Managers see only cashiers of their outlets (none yet), never owners or admins.
		if ms := e.call(http.MethodGet, base+"/members", area, nil, http.StatusOK)["members"].([]any); len(ms) != 0 {
			t.Fatalf("area manager sees members %v", ms)
		}
		e.call(http.MethodPost, base+"/members", area, map[string]any{"phone": "081299990000", "role": "admin"}, http.StatusForbidden)
	})

	t.Run("outlet manager sees only their outlet", func(t *testing.T) {
		got := ids(e.call(http.MethodGet, base+"/outlets", outletMgr, nil, http.StatusOK)["outlets"])
		if len(got) != 1 || got[0] != bandung {
			t.Fatalf("outlet manager outlets = %v", got)
		}
		e.call(http.MethodPost, base+"/static-qrs", outletMgr, map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-X", "scope": "outlet", "outlet_id": bandung}, http.StatusForbidden)
	})

	t.Run("new outlet added to a group joins the area manager's scope", func(t *testing.T) {
		cikini := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Cikini", "group_id": jaksel}, http.StatusCreated)["id"].(string)
		got := ids(e.call(http.MethodGet, base+"/outlets", area, nil, http.StatusOK)["outlets"])
		if !contains(got, cikini) {
			t.Fatalf("area manager should see new outlet: %v", got)
		}
	})

	t.Run("no access across businesses", func(t *testing.T) {
		other := e.signIn("081400000000", "+6281400000000")
		biz2 := e.call(http.MethodPost, "/v1/portal/businesses", other, map[string]string{"name": "Warung Lain"}, http.StatusCreated)["id"].(string)
		out2 := e.call(http.MethodPost, "/v1/portal/businesses/"+biz2+"/outlets", other, map[string]string{"name": "Depok"}, http.StatusCreated)["id"].(string)

		e.call(http.MethodGet, base+"/outlets", other, nil, http.StatusForbidden)
		// The owner of business 1 cannot reach business 2's outlet through business 1.
		e.call(http.MethodPost, base+"/outlets/"+out2+"/pairing-codes", owner, map[string]string{}, http.StatusNotFound)
		e.call(http.MethodPost, base+"/static-qrs", owner, map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-Y", "scope": "outlet", "outlet_id": out2}, http.StatusBadRequest)
	})

	t.Run("session cookie works and logout ends the session", func(t *testing.T) {
		e.call(http.MethodPost, "/v1/auth/otp", "", map[string]string{"phone": "081500000000"}, http.StatusAccepted)
		b, _ := json.Marshal(map[string]string{"phone": "081500000000", "code": e.otp.code("+6281500000000")})
		resp, err := http.Post(e.api.URL+"/v1/auth/verify", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		var cookie *http.Cookie
		for _, c := range resp.Cookies() {
			if c.Name == "bp_session" {
				cookie = c
			}
		}
		if cookie == nil || !cookie.HttpOnly {
			t.Fatalf("missing HttpOnly session cookie: %v", resp.Cookies())
		}
		req, _ := http.NewRequest(http.MethodGet, e.api.URL+"/v1/portal/me", nil)
		req.AddCookie(cookie)
		e.do(req, http.StatusOK)

		e.call(http.MethodPost, "/v1/auth/logout", cookie.Value, nil, http.StatusNoContent)
		e.call(http.MethodGet, "/v1/portal/me", cookie.Value, nil, http.StatusUnauthorized)
	})
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
