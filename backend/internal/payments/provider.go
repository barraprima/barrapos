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

// Provider is one payment aggregator. Only the webhook side is needed for
// P0; onboarding, dynamic QR, e-wallet and reports are added per the
// system design (section 4) when an aggregator is chosen.
type Provider interface {
	Name() string
	VerifyWebhook(h http.Header, body []byte) error
	ParseWebhook(body []byte) (WebhookEvent, error)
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
}

// DynamicQRProvider is implemented by providers that issue dynamic QRIS.
type DynamicQRProvider interface {
	CreateDynamicQR(ctx context.Context, r DynamicQRRequest) (DynamicQR, error)
}

// Registry finds a provider by name.
type Registry map[string]Provider

func NewRegistry(ps ...Provider) Registry {
	r := Registry{}
	for _, p := range ps {
		r[p.Name()] = p
	}
	return r
}
