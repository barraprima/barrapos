// Package payments owns payment facts reported by the aggregator:
// webhook events, static QR codes and confirmed payments. BarraPOS never
// moves money; it records what the aggregator reports.
package payments

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Webhook kinds understood by the pipeline.
const (
	KindPaymentPaid = "payment.paid"
)

// ErrBadSignature means the webhook did not come from the provider.
var ErrBadSignature = errors.New("invalid webhook signature")

// WebhookEvent is a provider webhook mapped onto our own fields.
type WebhookEvent struct {
	EventID string
	Kind    string
	Payment *PaidPayment // set when Kind == KindPaymentPaid
}

// PaidPayment is a payment the provider reports as paid.
type PaidPayment struct {
	ProviderTxID string
	QRRef        string // static QR reference, when paid by static QRIS
	IntentID     string // our payment_intent id (external_id), when dynamic
	Amount       int64
	Issuer       string
	PaidAt       time.Time
}

// Credentials are one merchant's keys at the aggregator (a row of
// payments.provider_account, decrypted). Nil for the sandbox provider.
type Credentials struct {
	AccountID   string
	Environment string // sandbox or production
	MerchantID  string
	ServerKey   string
	DOKU        *DOKUConfig
	// SignatureKey verifies notifications (Midtrans "Signature Secret
	// Key"). Empty = the provider signs with the Server Key.
	SignatureKey string
}

// Provider is one payment aggregator.
type Provider interface {
	Name() string
	// NeedsAccount is true when webhooks and calls are per merchant
	// account (Midtrans): the webhook URL then carries the account id.
	NeedsAccount() bool
	ParseWebhook(body []byte) (WebhookEvent, error)
}

// WebhookVerifier opts a provider into public HTTP ingress.
type WebhookVerifier interface {
	VerifyWebhook(c *Credentials, h http.Header, body []byte) error
}

// DynamicQRRequest asks the provider for a one-time QRIS for an amount.
type DynamicQRRequest struct {
	ExternalID string // our payment_intent id; comes back in the webhook
	Amount     int64
	ExpiresAt  time.Time
}

type DynamicQR struct {
	ProviderRef string
	QRString    string // EMV QRIS payload the app renders as a QR code
	QRImageURL  string // PNG of the QR, when the provider gives no string
}

// DynamicQRProvider is implemented by providers that issue dynamic QRIS.
type DynamicQRProvider interface {
	CreateDynamicQR(ctx context.Context, c *Credentials, r DynamicQRRequest) (DynamicQR, error)
	// CancelDynamicQR voids an unpaid QR. A payment that wins the race is
	// still recorded (paid_late).
	CancelDynamicQR(ctx context.Context, c *Credentials, externalID, providerRef string) error
}

// KeyChecker is implemented by providers that can test a merchant's keys
// before they are saved.
type KeyChecker interface {
	CheckKeys(ctx context.Context, c *Credentials) error
}

// ErrBadKeys means the aggregator rejected the merchant's keys.
var ErrBadKeys = errors.New("provider rejected the keys")

// Registry finds a provider by name.
type Registry map[string]Provider

func NewRegistry(ps ...Provider) Registry {
	r := Registry{}
	for _, p := range ps {
		r[p.Name()] = p
	}
	return r
}
