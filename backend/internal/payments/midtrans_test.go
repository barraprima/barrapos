package payments

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testKey = "SB-Mid-server-abc123cde456"

func notification(orderID, status, code, amount, key string) []byte {
	b, _ := json.Marshal(map[string]string{
		"transaction_id": "9f07920a-1111", "order_id": orderID, "status_code": code, "gross_amount": amount,
		"transaction_status": status, "payment_type": "qris", "issuer": "gopay", "acquirer": "gopay",
		"transaction_time": "2026-12-19 11:27:33", "settlement_time": "2026-12-19 11:30:44",
		"merchant_cross_reference_id": "KASIR-1", "fraud_status": "accept",
		"signature_key": MidtransSignature(orderID, code, amount, key),
	})
	return b
}

func TestMidtransWebhook(t *testing.T) {
	m := Midtrans{}
	creds := &Credentials{ServerKey: testKey}
	body := notification("pin_01JFZZZZZZZZZZZZZZZZZZZZZZ", "settlement", "200", "275000.00", testKey)
	if err := m.VerifyWebhook(creds, nil, body); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if err := m.VerifyWebhook(&Credentials{ServerKey: "other"}, nil, body); err != ErrBadSignature {
		t.Fatalf("wrong key verified: %v", err)
	}
	if err := m.VerifyWebhook(nil, nil, body); err != ErrBadSignature {
		t.Fatal("verified without credentials")
	}
	// With a Signature Secret Key stored, only that key verifies.
	signed := notification("pin_x", "settlement", "200", "1000.00", "sig-secret")
	if err := m.VerifyWebhook(&Credentials{ServerKey: testKey, SignatureKey: "sig-secret"}, nil, signed); err != nil {
		t.Fatalf("signature key: %v", err)
	}
	if err := m.VerifyWebhook(&Credentials{ServerKey: testKey, SignatureKey: "sig-secret"}, nil, body); err != ErrBadSignature {
		t.Fatal("server-key signature accepted although a signature key is stored")
	}
	ev, err := m.ParseWebhook(body)
	if err != nil {
		t.Fatal(err)
	}
	pp := ev.Payment
	if ev.Kind != KindPaymentPaid || ev.EventID != "9f07920a-1111:settlement" || pp.Amount != 275000 ||
		pp.IntentID != "pin_01JFZZZZZZZZZZZZZZZZZZZZZZ" || pp.QRRef != "" {
		t.Fatalf("event %+v payment %+v", ev, pp)
	}
	if want := time.Date(2026, 12, 19, 4, 30, 44, 0, time.UTC); !pp.PaidAt.Equal(want) {
		t.Fatalf("paid_at %v, want %v", pp.PaidAt.UTC(), want)
	}

	static, _ := m.ParseWebhook(notification("GP-STATIC-1", "settlement", "200", "15000.00", testKey))
	if static.Payment.QRRef != "KASIR-1" || static.Payment.IntentID != "" {
		t.Fatalf("static payment %+v", static.Payment)
	}
	pending, _ := m.ParseWebhook(notification("pin_x", "pending", "201", "15000.00", testKey))
	if pending.Kind != "payment.pending" || pending.Payment != nil {
		t.Fatalf("pending event %+v", pending)
	}
	if _, err := m.ParseWebhook(notification("x", "settlement", "200", "100.50", testKey)); err == nil {
		t.Fatal("accepted a fractional rupiah amount")
	}
}

func TestMidtransAPI(t *testing.T) {
	var charge map[string]any
	var appendHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _, _ := r.BasicAuth()
		if user != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"status_code":"401","status_message":"Unknown Merchant server_key/id"}`)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/charge":
			_ = json.NewDecoder(r.Body).Decode(&charge)
			appendHeader = r.Header.Get("X-Override-Notification")
			_, _ = io.WriteString(w, `{"status_code":"201","transaction_id":"tx-1","transaction_status":"pending",
				"actions":[{"name":"generate-qr-code","method":"GET","url":"https://api.sandbox.midtrans.com/v2/qris/tx-1/qr-code"}]}`)
		case r.URL.Path == "/v2/pin_denied/cancel":
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"error":"Access denied"}`)
		case r.URL.Path == "/v2/pin_paid/cancel":
			_, _ = io.WriteString(w, `{"status_code":"412","status_message":"Merchant cannot modify the status of the transaction"}`)
		default:
			_, _ = io.WriteString(w, `{"status_code":"404","status_message":"Transaction doesn't exist."}`)
		}
	}))
	defer srv.Close()
	m := Midtrans{BaseURL: srv.URL, HookBaseURL: "https://hooks.example"}
	creds := &Credentials{AccountID: "pac_1", ServerKey: testKey}
	ctx := context.Background()

	qr, err := m.CreateDynamicQR(ctx, creds, DynamicQRRequest{ExternalID: "pin_1", Amount: 25000, ExpiresAt: time.Now().Add(5 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if qr.ProviderRef != "tx-1" || qr.QRImageURL == "" {
		t.Fatalf("qr %+v", qr)
	}
	td := charge["transaction_details"].(map[string]any)
	exp := charge["custom_expiry"].(map[string]any)
	if charge["payment_type"] != "qris" || td["order_id"] != "pin_1" || td["gross_amount"].(float64) != 25000 || exp["expiry_duration"].(float64) != 5 {
		t.Fatalf("charge body %v", charge)
	}
	if appendHeader != "https://hooks.example/hooks/midtrans/payment" {
		t.Fatalf("X-Override-Notification %q", appendHeader)
	}
	if err := m.CheckKeys(ctx, creds); err != nil {
		t.Fatalf("valid key rejected: %v", err)
	}
	if err := m.CheckKeys(ctx, &Credentials{ServerKey: "SB-Mid-server-wrong"}); err != ErrBadKeys {
		t.Fatalf("wrong key: %v", err)
	}
	if err := m.CancelDynamicQR(ctx, creds, "pin_denied", ""); !errors.Is(err, ErrCancelNotAllowed) {
		t.Fatalf("403 on cancel: %v, want ErrCancelNotAllowed", err)
	}
	if err := m.CancelDynamicQR(ctx, creds, "pin_paid", ""); err != nil {
		t.Fatalf("cancel of a final transaction should be a no-op: %v", err)
	}
}
