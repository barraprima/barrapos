package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// app calls a device route with a device token and optional staff token.
func (e *env) app(method, path, access, staffToken string, in any, want int) map[string]any {
	e.t.Helper()
	b, _ := json.Marshal(in)
	if in == nil {
		b = nil
	}
	req, _ := http.NewRequest(method, e.api.URL+"/v1/app"+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+access)
	if staffToken != "" {
		req.Header.Set("X-Staff-Token", staffToken)
	}
	return e.do(req, want)
}

// pairPortal pairs a cashier device through the portal and returns its access token.
func (e *env) pairPortal(owner, base, outletID string) string {
	e.t.Helper()
	code := e.call(http.MethodPost, base+"/outlets/"+outletID+"/pairing-codes", owner, map[string]string{}, http.StatusCreated)["code"].(string)
	rt := e.call(http.MethodPost, "/v1/app/pair", "", map[string]string{"code": code}, http.StatusCreated)["refresh_token"].(string)
	return e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": rt}, http.StatusOK)["access_token"].(string)
}

// addCashier creates a cashier account (role cashier) for the outlets.
func (e *env) addCashier(owner, base, name, email string, outlets ...string) map[string]any {
	e.t.Helper()
	return e.call(http.MethodPost, base+"/members", owner, map[string]any{
		"name": name, "email": email, "password": "kasir-" + name, "role": "cashier", "outlet_ids": outlets,
	}, http.StatusCreated)
}

// posLogin logs an account in on the POS app (one install) and returns
// the device access token, the staff token and the POS profile id.
func (e *env) posLogin(email, password, install string) (dev, staffTok, profile string) {
	e.t.Helper()
	code, out := e.login(map[string]any{"email": email, "password": password, "install_id": install})
	if code != http.StatusOK {
		e.t.Fatalf("POS login %s: %d %v", email, code, out)
	}
	dev = e.call(http.MethodPost, "/v1/app/token", "", map[string]string{"refresh_token": out["refresh_token"].(string)}, http.StatusOK)["access_token"].(string)
	return dev, out["staff_token"].(string), out["member_id"].(string)
}

// cashierLogin creates a cashier for one outlet and logs them in.
func (e *env) cashierLogin(owner, base, name, outlet string) (dev, staffTok, profile string) {
	e.t.Helper()
	email := strings.ToLower(name) + "@" + outlet + ".test"
	e.addCashier(owner, base, name, email, outlet)
	return e.posLogin(email, "kasir-"+name, "inst-"+name+"-"+outlet)
}

func TestCashierShiftAndLedger(t *testing.T) {
	e := setup(t)
	owner := e.signIn("081211112222", "+6281211112222")
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet", "business_day_cutoff": "04:00"}, http.StatusCreated)["id"].(string)
	kemang := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Kemang"}, http.StatusCreated)["id"].(string)
	e.opsCall(http.MethodPost, "/businesses/"+biz+"/static-qrs", map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-L-TEBET", "scope": "outlet", "outlet_id": tebet}, http.StatusCreated)
	e.opsCall(http.MethodPost, "/businesses/"+biz+"/static-qrs", map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-L-BIZ", "scope": "business", "announce_outlet_ids": []string{tebet, kemang}}, http.StatusCreated)
	qris := e.call(http.MethodGet, base+"/qris", owner, nil, http.StatusOK)
	if st := qris["stickers"].([]any); len(st) != 2 || st[0].(map[string]any)["provider"] != nil {
		t.Fatalf("portal QRIS status %v", qris)
	}
	e.call(http.MethodPost, base+"/static-qrs", owner, map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-X", "scope": "outlet", "outlet_id": tebet}, http.StatusNotFound) // owners never register provider QRs

	e.call(http.MethodPost, base+"/members", owner, map[string]any{"name": "X", "email": "x@kopi.test", "password": "123", "role": "cashier", "outlet_ids": []string{tebet}}, http.StatusBadRequest)
	e.addCashier(owner, base, "Budi", "budi@kopi.test", kemang)
	dev, staffTok, rina := e.cashierLogin(owner, base, "Rina", tebet)

	t.Run("a cashier logs in at their own outlet only", func(t *testing.T) {
		code, out := e.login(map[string]any{"email": "budi@kopi.test", "password": "kasir-Budi", "install_id": "inst-budi", "outlet_id": tebet})
		if code != http.StatusForbidden || errCode(out) != "no_outlet" {
			t.Fatalf("Budi at Tebet: %d %v", code, out)
		}
	})
	e.app(http.MethodPost, "/cash-sales", dev, "", map[string]any{"amount": 1000, "client_request_id": "x"}, http.StatusUnauthorized)

	t.Run("cash sale needs an open shift and is idempotent", func(t *testing.T) {
		e.app(http.MethodPost, "/cash-sales", dev, staffTok, map[string]any{"amount": 12000, "client_request_id": "c1"}, http.StatusConflict)
		e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 200000}, http.StatusCreated)
		e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 1}, http.StatusConflict)
		a := e.app(http.MethodPost, "/cash-sales", dev, staffTok, map[string]any{"amount": 300000, "client_request_id": "c1"}, http.StatusCreated)
		b := e.app(http.MethodPost, "/cash-sales", dev, staffTok, map[string]any{"amount": 300000, "client_request_id": "c1"}, http.StatusCreated)
		if a["id"] != b["id"] {
			t.Fatalf("retry created a second entry: %v vs %v", a["id"], b["id"])
		}
		c2 := e.app(http.MethodPost, "/cash-sales", dev, staffTok, map[string]any{"amount": 22000, "client_request_id": "c2", "note": "Meja 4"}, http.StatusCreated)
		if c2["member_id"] != rina {
			t.Fatalf("cash sale member %v, want Rina's POS profile %s", c2["member_id"], rina)
		}
	})

	t.Run("static QRIS lands in the ledger without shift or cashier", func(t *testing.T) {
		e.webhook(paid("evt-l1", "tx-l1", "QR-L-TEBET", 25000), true)
		e.webhook(paid("evt-l2", "tx-l2", "QR-L-BIZ", 18000), true)
		waitFor(t, func() bool {
			var n int
			_ = e.pool.QueryRow(e.ctx, `select count(*) from ledger.entry where payment_id is not null`).Scan(&n)
			return n == 2
		})
		var shift, member, outlet *string
		err := e.pool.QueryRow(e.ctx, `select e.shift_id, e.member_id, e.outlet_id from ledger.entry e join payments.payment p on p.id = e.payment_id where p.provider_tx_id = 'tx-l1'`).Scan(&shift, &member, &outlet)
		if err != nil {
			t.Fatal(err)
		}
		if shift != nil || member != nil || outlet == nil || *outlet != tebet {
			t.Fatalf("static entry: shift=%v member=%v outlet=%v", shift, member, outlet)
		}
		feed := e.app(http.MethodGet, "/feed?since="+time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), dev, "", nil, http.StatusOK)["entries"].([]any)
		if len(feed) != 3 { // two cash sales + the outlet's static QRIS (not the business QR)
			t.Fatalf("device feed has %d entries, want 3", len(feed))
		}
	})

	t.Run("closing the shift needs a reason when cash does not match", func(t *testing.T) {
		cur := e.app(http.MethodGet, "/shifts/current", dev, "", nil, http.StatusOK)
		open := e.call(http.MethodGet, base+"/shifts", owner, nil, http.StatusOK)["shifts"].([]any)[0].(map[string]any)
		if open["expected_cash"].(float64) != 522000 || open["cash_sales"].(float64) != 322000 {
			t.Fatalf("portal open shift = %v", open)
		}
		if cur["expected_cash"].(float64) != 522000 || cur["cash_sales"].(float64) != 322000 {
			t.Fatalf("current shift = %v", cur)
		}
		e.app(http.MethodPost, "/shifts/close", dev, staffTok, map[string]any{"counted_cash": 500000}, http.StatusUnprocessableEntity)
		closed := e.app(http.MethodPost, "/shifts/close", dev, staffTok, map[string]any{"counted_cash": 500000, "variance_reason": "Kembalian salah"}, http.StatusOK)
		if closed["variance"].(float64) != -22000 {
			t.Fatalf("variance = %v, want -22000", closed["variance"])
		}
		shifts := e.call(http.MethodGet, base+"/shifts", owner, nil, http.StatusOK)["shifts"].([]any)
		if len(shifts) != 1 || shifts[0].(map[string]any)["variance_reason"] != "Kembalian salah" ||
			shifts[0].(map[string]any)["cash_sales"].(float64) != 322000 {
			t.Fatalf("portal shifts = %v", shifts)
		}
	})

	t.Run("portal totals: owner sees everything, outlet manager never sees business QR", func(t *testing.T) {
		rows := e.call(http.MethodGet, base+"/summary", owner, nil, http.StatusOK)["rows"].([]any)
		totals := map[string]float64{}
		for _, r := range rows {
			m := r.(map[string]any)
			totals[m["outlet_id"].(string)+"/"+m["method"].(string)] += m["gross"].(float64)
		}
		if totals[tebet+"/cash"] != 322000 || totals[tebet+"/qris_static"] != 25000 || totals["/qris_static"] != 18000 {
			t.Fatalf("owner summary = %v", totals)
		}

		e.call(http.MethodPost, base+"/members", owner, map[string]any{"phone": "081277778888", "role": "outlet_manager", "outlet_ids": []string{tebet}}, http.StatusCreated)
		mgr := e.signIn("081277778888", "+6281277778888")
		tx := e.call(http.MethodGet, base+"/transactions", mgr, nil, http.StatusOK)["transactions"].([]any)
		for _, x := range tx {
			if x.(map[string]any)["outlet_id"] != tebet {
				t.Fatalf("outlet manager saw %v", x)
			}
		}
		if len(tx) != 3 {
			t.Fatalf("outlet manager transactions = %d, want 3", len(tx))
		}
		e.call(http.MethodGet, base+"/transactions?outlet_id=unassigned", mgr, nil, http.StatusForbidden)
		e.call(http.MethodGet, base+"/transactions?outlet_id="+kemang, mgr, nil, http.StatusForbidden)
		un := e.call(http.MethodGet, base+"/transactions?outlet_id=unassigned", owner, nil, http.StatusOK)["transactions"].([]any)
		if len(un) != 1 || un[0].(map[string]any)["amount"].(float64) != 18000 {
			t.Fatalf("unassigned = %v", un)
		}
	})
}
