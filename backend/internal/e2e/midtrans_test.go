package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/barraprima/barrapos/backend/internal/payments"
	"github.com/barraprima/barrapos/backend/internal/platform/config"
)

const (
	midtransKey = "SB-Mid-server-e2e-key-0001"
	midtransSig = "e2e-signature-secret"
)

// fakeMidtrans answers the Core API calls BarraPOS makes.
type fakeMidtrans struct {
	mu        sync.Mutex
	cancelled []string
}

func (f *fakeMidtrans) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if user, _, _ := r.BasicAuth(); user != midtransKey {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"status_code":"401","status_message":"Unknown Merchant server_key/id"}`)
		return
	}
	switch {
	case r.URL.Path == "/v2/charge":
		var in struct {
			TD struct {
				OrderID string `json:"order_id"`
			} `json:"transaction_details"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		_, _ = io.WriteString(w, `{"status_code":"201","transaction_id":"mt-`+in.TD.OrderID+`","transaction_status":"pending",
			"actions":[{"name":"generate-qr-code","method":"GET","url":"https://api.sandbox.midtrans.com/v2/qris/mt-`+in.TD.OrderID+`/qr-code"}]}`)
	case strings.HasSuffix(r.URL.Path, "/cancel"):
		f.mu.Lock()
		f.cancelled = append(f.cancelled, strings.Split(r.URL.Path, "/")[2])
		f.mu.Unlock()
		_, _ = io.WriteString(w, `{"status_code":"200","transaction_status":"cancel"}`)
	default:
		_, _ = io.WriteString(w, `{"status_code":"404","status_message":"Transaction doesn't exist."}`)
	}
}

func (f *fakeMidtrans) wasCancelled(orderID string, wait time.Duration) bool {
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for _, c := range f.cancelled {
			if c == orderID {
				f.mu.Unlock()
				return true
			}
		}
		f.mu.Unlock()
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// midtransNotify posts a Midtrans notification for an account.
func (e *env) midtransNotify(accountID, key, orderID, txID, status, amount, crossRef string) (int, map[string]any) {
	e.t.Helper()
	code := map[string]string{"settlement": "200", "pending": "201", "expire": "202"}[status]
	body, _ := json.Marshal(map[string]string{
		"transaction_id": txID, "order_id": orderID, "status_code": code, "gross_amount": amount,
		"transaction_status": status, "payment_type": "qris", "issuer": "dana", "acquirer": "gopay",
		"transaction_time":            time.Now().In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02 15:04:05"),
		"settlement_time":             time.Now().In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02 15:04:05"),
		"merchant_cross_reference_id": crossRef, "fraud_status": "accept",
		"signature_key": payments.MidtransSignature(orderID, code, amount, key),
	})
	resp, err := http.Post(e.ingress.URL+"/hooks/midtrans/"+accountID+"/payment", "application/json", bytes.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func TestMidtrans(t *testing.T) {
	fake := &fakeMidtrans{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	e := setup(t, func(c *config.Config) {
		c.MidtransBaseURL = srv.URL
		c.HookBaseURL = "https://hooks.barrapos.test"
	})
	owner := e.signIn("081255556666", "+6281255556666")
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)

	e.call(http.MethodPost, base+"/payment-accounts", owner, map[string]string{"provider": "midtrans", "environment": "sandbox", "server_key": "SB-Mid-server-wrong-key"}, http.StatusUnprocessableEntity)
	acct := e.call(http.MethodPost, base+"/payment-accounts", owner, map[string]string{"provider": "midtrans", "environment": "sandbox", "merchant_id": "G123", "server_key": midtransKey}, http.StatusCreated)
	accountID := acct["id"].(string)
	if acct["notification_url"] != "https://hooks.barrapos.test/hooks/midtrans/"+accountID+"/payment" || acct["key_hint"] != "…0001" || acct["server_key"] != nil {
		t.Fatalf("account %v", acct)
	}
	e.call(http.MethodPost, base+"/payment-accounts", owner, map[string]string{"provider": "midtrans", "environment": "sandbox", "server_key": midtransKey}, http.StatusConflict)
	var sealed []byte
	_ = e.pool.QueryRow(e.ctx, `select server_key_enc from payments.provider_account where id = $1`, accountID).Scan(&sealed)
	if len(sealed) == 0 || bytes.Contains(sealed, []byte(midtransKey)) {
		t.Fatal("server key is not encrypted at rest")
	}

	rina := e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "Rina", "pin": "1234", "outlet_ids": []string{tebet}}, http.StatusCreated)["id"].(string)
	dev := e.pairPortal(owner, base, tebet)
	staffTok := e.app(http.MethodPost, "/staff/sign-in", dev, "", map[string]string{"member_id": rina, "pin": "1234"}, http.StatusOK)["staff_token"].(string)
	e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 0}, http.StatusCreated)
	phone := e.connect(dev)

	t.Run("dynamic QRIS is charged at Midtrans and paid by notification", func(t *testing.T) {
		it := e.app(http.MethodPost, "/payment-intents", dev, staffTok, map[string]any{"amount": 25000, "client_request_id": "m1"}, http.StatusCreated)
		id := it["id"].(string)
		if !strings.HasSuffix(it["qr_image_url"].(string), "/qr-code") {
			t.Fatalf("intent %v", it)
		}
		if code, _ := e.midtransNotify(accountID, "SB-Mid-server-forged", id, "mt-"+id, "settlement", "25000.00", ""); code != http.StatusUnauthorized {
			t.Fatalf("forged notification: status %d", code)
		}
		if code, out := e.midtransNotify(accountID, midtransKey, id, "mt-"+id, "pending", "25000.00", ""); code != http.StatusOK {
			t.Fatalf("pending notification: %d %v", code, out)
		}
		if code, out := e.midtransNotify(accountID, midtransKey, id, "mt-"+id, "settlement", "25000.00", ""); code != http.StatusOK || out["status"] != "accepted" {
			t.Fatalf("settlement notification: %d %v", code, out)
		}
		d := phone.delivery(5 * time.Second)
		if d["intent_id"] != id || d["method"] != "qris_dynamic" {
			t.Fatalf("delivery %v", d)
		}
		phone.ack(d)
		if _, out := e.midtransNotify(accountID, midtransKey, id, "mt-"+id, "settlement", "25000.00", ""); out["status"] != "duplicate" {
			t.Fatalf("retried notification %v, want duplicate", out)
		}
		got := e.app(http.MethodGet, "/payment-intents/"+id, dev, "", nil, http.StatusOK)
		if got["status"] != "paid" {
			t.Fatalf("intent %v", got)
		}
	})

	t.Run("cancelling an intent voids it at Midtrans", func(t *testing.T) {
		it := e.app(http.MethodPost, "/payment-intents", dev, staffTok, map[string]any{"amount": 12000, "client_request_id": "m2"}, http.StatusCreated)
		e.app(http.MethodPost, "/payment-intents/"+it["id"].(string)+"/cancel", dev, "", nil, http.StatusOK)
		if !fake.wasCancelled(it["id"].(string), 5*time.Second) {
			t.Fatal("Midtrans cancel was not called")
		}
	})

	t.Run("signature secret key replaces the server key for notifications", func(t *testing.T) {
		e.call(http.MethodPut, base+"/payment-accounts/"+accountID+"/signature-key", owner, map[string]string{"signature_secret_key": midtransSig}, http.StatusNoContent)
		list := e.call(http.MethodGet, base+"/payment-accounts", owner, nil, http.StatusOK)["items"].([]any)
		if list[0].(map[string]any)["has_signature_key"] != true {
			t.Fatalf("accounts %v", list)
		}
		if code, _ := e.midtransNotify(accountID, midtransKey, "pin_none", "mt-none", "pending", "1000.00", ""); code != http.StatusUnauthorized {
			t.Fatalf("server-key signed notification: status %d, want 401", code)
		}
		if code, _ := e.midtransNotify(accountID, midtransSig, "pin_none", "mt-none", "pending", "1000.00", ""); code != http.StatusOK {
			t.Fatalf("signature-key signed notification: status %d", code)
		}
	})

	t.Run("static QRIS settlement announces on the QR's outlet", func(t *testing.T) {
		e.call(http.MethodPost, base+"/static-qrs", owner, map[string]any{"account_id": accountID, "provider_qr_ref": "KASIR-1", "scope": "outlet", "outlet_id": tebet}, http.StatusCreated)
		e.midtransNotify(accountID, midtransSig, "GP-STATIC-1", "mt-static-1", "settlement", "15000.00", "KASIR-1")
		d := phone.delivery(5 * time.Second)
		if d["method"] != "qris_static" || d["amount"].(float64) != 15000 {
			t.Fatalf("delivery %v", d)
		}
		phone.ack(d)
		// No reference sent, but the account has one static QR: still matched.
		e.midtransNotify(accountID, midtransSig, "GP-STATIC-2", "mt-static-2", "settlement", "8000.00", "")
		phone.ack(phone.delivery(5 * time.Second))
	})

	t.Run("unknown account is 404", func(t *testing.T) {
		if code, _ := e.midtransNotify("pac_unknown", midtransKey, "x", "y", "settlement", "1000.00", ""); code != http.StatusNotFound {
			t.Fatalf("status %d", code)
		}
	})
}
