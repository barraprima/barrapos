package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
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

func TestCashierShiftAndLedger(t *testing.T) {
	e := setup(t)
	owner := e.signIn("081211112222", "+6281211112222")
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet", "business_day_cutoff": "04:00"}, http.StatusCreated)["id"].(string)
	kemang := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Kemang"}, http.StatusCreated)["id"].(string)
	e.call(http.MethodPost, base+"/static-qrs", owner, map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-L-TEBET", "scope": "outlet", "outlet_id": tebet}, http.StatusCreated)
	e.call(http.MethodPost, base+"/static-qrs", owner, map[string]any{"provider": "sandbox", "provider_qr_ref": "QR-L-BIZ", "scope": "business", "announce_outlet_ids": []string{tebet, kemang}}, http.StatusCreated)
	if qs := e.call(http.MethodGet, base+"/static-qrs", owner, nil, http.StatusOK)["items"].([]any); len(qs) != 2 {
		t.Fatalf("static QR list has %d items", len(qs))
	}

	rina := e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "Rina", "pin": "1234", "outlet_ids": []string{tebet}}, http.StatusCreated)["id"].(string)
	budi := e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "Budi", "pin": "5678", "outlet_ids": []string{kemang}}, http.StatusCreated)["id"].(string)
	e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "X", "pin": "12", "outlet_ids": []string{tebet}}, http.StatusBadRequest)

	dev := e.pairPortal(owner, base, tebet)

	t.Run("device roster shows only staff of its outlet", func(t *testing.T) {
		got := ids(e.app(http.MethodGet, "/staff", dev, "", nil, http.StatusOK)["staff"])
		if len(got) != 1 || got[0] != rina {
			t.Fatalf("roster = %v, want only Rina", got)
		}
	})

	t.Run("PIN: wrong outlet and wrong PIN fail; five failures lock the device", func(t *testing.T) {
		other := e.pairPortal(owner, base, tebet)
		e.app(http.MethodPost, "/staff/sign-in", other, "", map[string]string{"member_id": budi, "pin": "5678"}, http.StatusUnauthorized)
		for i := 0; i < 4; i++ {
			e.app(http.MethodPost, "/staff/sign-in", other, "", map[string]string{"member_id": rina, "pin": "0000"}, http.StatusUnauthorized)
		}
		e.app(http.MethodPost, "/staff/sign-in", other, "", map[string]string{"member_id": rina, "pin": "1234"}, http.StatusTooManyRequests)
	})

	staffTok := e.app(http.MethodPost, "/staff/sign-in", dev, "", map[string]string{"member_id": rina, "pin": "1234"}, http.StatusOK)["staff_token"].(string)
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
		e.app(http.MethodPost, "/cash-sales", dev, staffTok, map[string]any{"amount": 22000, "client_request_id": "c2", "note": "Meja 4"}, http.StatusCreated)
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
