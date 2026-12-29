package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Sandbox is our own test provider. It lets P0 run end to end, and the
// canary check use it, before a real aggregator adapter exists.
//
// Webhook body:
//
//	{"event_id":"evt_1","type":"payment.paid","tx_id":"tx_1","qr_ref":"QR-TEBET",
//	 "amount":25000,"issuer":"DANA","paid_at":"2026-12-19T05:42:10Z"}
//
// Header X-Sandbox-Signature: hex(HMAC-SHA256(secret, body)).
type Sandbox struct{ Secret string }

const SandboxSignatureHeader = "X-Sandbox-Signature"

func (Sandbox) Name() string { return "sandbox" }

func (Sandbox) NeedsAccount() bool { return false }

func (s Sandbox) VerifyWebhook(_ *Credentials, h http.Header, body []byte) error {
	if s.Secret == "" {
		return ErrBadSignature
	}
	got, err := hex.DecodeString(h.Get(SandboxSignatureHeader))
	if err != nil || !hmac.Equal(got, s.Sign(body)) {
		return ErrBadSignature
	}
	return nil
}

// Sign returns the HMAC of body. Used by tests and the dev-webhook command.
func (s Sandbox) Sign(body []byte) []byte {
	m := hmac.New(sha256.New, []byte(s.Secret))
	m.Write(body)
	return m.Sum(nil)
}

type sandboxBody struct {
	EventID  string    `json:"event_id"`
	Type     string    `json:"type"`
	TxID     string    `json:"tx_id"`
	QRRef    string    `json:"qr_ref"`
	IntentID string    `json:"external_id"`
	Amount   int64     `json:"amount"`
	Issuer   string    `json:"issuer"`
	PaidAt   time.Time `json:"paid_at"`
}

func (Sandbox) ParseWebhook(body []byte) (WebhookEvent, error) {
	var b sandboxBody
	if err := json.Unmarshal(body, &b); err != nil {
		return WebhookEvent{}, fmt.Errorf("decode: %w", err)
	}
	if b.EventID == "" || b.Type == "" {
		return WebhookEvent{}, fmt.Errorf("event_id and type are required")
	}
	ev := WebhookEvent{EventID: b.EventID, Kind: b.Type}
	if b.Type == KindPaymentPaid {
		if b.TxID == "" || b.Amount <= 0 || b.PaidAt.IsZero() || (b.QRRef == "" && b.IntentID == "") {
			return WebhookEvent{}, fmt.Errorf("payment.paid needs tx_id, amount, paid_at and qr_ref or external_id")
		}
		ev.Payment = &PaidPayment{
			ProviderTxID: b.TxID, QRRef: b.QRRef, IntentID: b.IntentID,
			Amount: b.Amount, Issuer: b.Issuer, PaidAt: b.PaidAt,
		}
	}
	return ev, nil
}

// CreateDynamicQR returns a fake payload. It is not a valid QRIS string;
// the sandbox only pays through dev-webhook with external_id.
func (Sandbox) CreateDynamicQR(_ context.Context, _ *Credentials, r DynamicQRRequest) (DynamicQR, error) {
	return DynamicQR{
		ProviderRef: "sbx_" + r.ExternalID,
		QRString:    fmt.Sprintf("SANDBOX-QRIS|%s|%d", r.ExternalID, r.Amount),
	}, nil
}

func (Sandbox) CancelDynamicQR(context.Context, *Credentials, string, string) error { return nil }
