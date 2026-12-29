package payments

import (
	"bytes"
	"context"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// Midtrans Core API adapter (QRIS).
//
// Each merchant has its own Midtrans account and Server Key; BarraPOS
// never holds funds. The owner pastes the Server Key in the portal and
// sets the Payment Notification URL in the Midtrans dashboard to
// {hooks}/hooks/midtrans/{account_id}/payment.
//
//   - Dynamic QRIS: POST /v2/charge, payment_type qris, order_id = our
//     payment_intent id.
//   - Static QRIS: GoPay Static QRIS made in the Midtrans dashboard. No
//     order exists first; Midtrans sends a settlement notification per
//     payment. merchant_cross_reference_id identifies the QR.
//   - Notification signature: SHA512(order_id + status_code +
//     gross_amount + Signature Secret Key), hex. The Signature Secret Key
//     is its own key under Settings > Access Keys; older accounts sign
//     with the Server Key, used when no signature key is stored.
//
// Docs: https://docs.midtrans.com/reference/qris,
// https://docs.midtrans.com/docs/https-notification-webhooks
type Midtrans struct {
	// BaseURL overrides the API host (tests). Empty = by environment.
	BaseURL string
	// HookBaseURL is our public ingress URL, e.g. https://hooks.barrapos.id.
	// When set, dynamic charges carry X-Override-Notification with our one
	// webhook URL, so payments reach us even before the dashboard URL is set.
	HookBaseURL string
	// Acquirer for dynamic QRIS: "gopay" (default) or "airpay shopee".
	Acquirer string
	Client   *http.Client
}

const (
	midtransSandboxURL    = "https://api.sandbox.midtrans.com"
	midtransProductionURL = "https://api.midtrans.com"
)

// Midtrans sends local times in WIB without a zone.
var wib = time.FixedZone("WIB", 7*3600)

func (Midtrans) Name() string       { return "midtrans" }
func (Midtrans) NeedsAccount() bool { return true }

// WebhookURL is the one notification URL for every Midtrans account, set
// in each merchant's dashboard. The account is found from the
// notification itself (see WebhookAccountHint).
func (m Midtrans) WebhookURL(string) string {
	return strings.TrimRight(m.HookBaseURL, "/") + "/hooks/midtrans/payment"
}

// WebhookAccountHint returns what identifies the account in a
// notification: the merchant and our order id (the payment intent).
func (Midtrans) WebhookAccountHint(body []byte) (merchantID, orderID string) {
	var n midtransNotification
	_ = json.Unmarshal(body, &n)
	return n.MerchantID, n.OrderID
}

func (m Midtrans) base(c *Credentials) string {
	if m.BaseURL != "" {
		return strings.TrimRight(m.BaseURL, "/")
	}
	if c.Environment == "production" {
		return midtransProductionURL
	}
	return midtransSandboxURL
}

func (m Midtrans) client() *http.Client {
	if m.Client != nil {
		return m.Client
	}
	return &http.Client{Timeout: 15 * time.Second, Transport: httpx.Transport{}}
}

// midtransNotification is the notification body, and also the status
// API response (same fields).
type midtransNotification struct {
	TransactionID          string `json:"transaction_id"`
	OrderID                string `json:"order_id"`
	StatusCode             string `json:"status_code"`
	GrossAmount            string `json:"gross_amount"`
	SignatureKey           string `json:"signature_key"`
	TransactionStatus      string `json:"transaction_status"`
	FraudStatus            string `json:"fraud_status"`
	PaymentType            string `json:"payment_type"`
	TransactionTime        string `json:"transaction_time"`
	SettlementTime         string `json:"settlement_time"`
	Issuer                 string `json:"issuer"`
	Acquirer               string `json:"acquirer"`
	MerchantID             string `json:"merchant_id"`
	MerchantCrossReference string `json:"merchant_cross_reference_id"`
	StatusMessage          string `json:"status_message"`
}

// Signature computes the notification signature. Exported for tests and
// the dev-webhook command.
func MidtransSignature(orderID, statusCode, grossAmount, serverKey string) string {
	sum := sha512.Sum512([]byte(orderID + statusCode + grossAmount + serverKey))
	return hex.EncodeToString(sum[:])
}

func (Midtrans) VerifyWebhook(c *Credentials, _ http.Header, body []byte) error {
	if c == nil {
		return ErrBadSignature
	}
	key := c.SignatureKey
	if key == "" {
		key = c.ServerKey
	}
	if key == "" {
		return ErrBadSignature
	}
	var n midtransNotification
	if err := json.Unmarshal(body, &n); err != nil || n.SignatureKey == "" {
		return ErrBadSignature
	}
	want := MidtransSignature(n.OrderID, n.StatusCode, n.GrossAmount, key)
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(n.SignatureKey)), []byte(want)) != 1 {
		return ErrBadSignature
	}
	return nil
}

func (Midtrans) ParseWebhook(body []byte) (WebhookEvent, error) {
	var n midtransNotification
	if err := json.Unmarshal(body, &n); err != nil {
		return WebhookEvent{}, fmt.Errorf("decode: %w", err)
	}
	return n.event()
}

func (n midtransNotification) event() (WebhookEvent, error) {
	if n.TransactionID == "" || n.TransactionStatus == "" {
		return WebhookEvent{}, errors.New("transaction_id and transaction_status are required")
	}
	// Midtrans has no event id; one event per status of a transaction.
	ev := WebhookEvent{EventID: n.TransactionID + ":" + n.TransactionStatus, Kind: "payment." + n.TransactionStatus}
	paid := n.TransactionStatus == "settlement" ||
		(n.TransactionStatus == "capture" && (n.FraudStatus == "" || n.FraudStatus == "accept"))
	if !paid {
		return ev, nil
	}
	amount, err := parseRupiah(n.GrossAmount)
	if err != nil {
		return WebhookEvent{}, err
	}
	paidAt := n.SettlementTime
	if paidAt == "" {
		paidAt = n.TransactionTime
	}
	at, err := time.ParseInLocation("2006-01-02 15:04:05", paidAt, wib)
	if err != nil {
		return WebhookEvent{}, fmt.Errorf("settlement_time: %w", err)
	}
	pp := &PaidPayment{ProviderTxID: n.TransactionID, Amount: amount, Issuer: n.Issuer, PaidAt: at}
	if ids.HasPrefix(n.OrderID, "pin") {
		pp.IntentID = n.OrderID
	} else {
		pp.QRRef = n.MerchantCrossReference // static QRIS; may be empty
	}
	ev.Kind = KindPaymentPaid
	ev.Payment = pp
	return ev, nil
}

// parseRupiah reads "275000.00" as 275000. IDR has no minor unit in QRIS.
func parseRupiah(s string) (int64, error) {
	whole, frac, _ := strings.Cut(s, ".")
	if strings.Trim(frac, "0") != "" {
		return 0, fmt.Errorf("gross_amount %q has a fraction", s)
	}
	v, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("gross_amount %q is not a positive amount", s)
	}
	return v, nil
}

type midtransError struct {
	HTTPStatus int
	StatusCode string
	Message    string
}

func (e *midtransError) Error() string {
	return fmt.Sprintf("midtrans: http %d, status_code %s: %s", e.HTTPStatus, e.StatusCode, e.Message)
}

// call sends a request and decodes the body into out. Midtrans puts its
// own status_code in the body; a non-2xx one is returned as *midtransError.
func (m Midtrans) call(ctx context.Context, c *Credentials, method, path string, in any, header http.Header, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, m.base(c)+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.ServerKey, "")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := m.client().Do(req)
	if err != nil {
		return fmt.Errorf("midtrans: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("midtrans: read body: %w", err)
	}
	var head struct {
		StatusCode    string `json:"status_code"`
		StatusMessage string `json:"status_message"`
	}
	_ = json.Unmarshal(raw, &head)
	if resp.StatusCode >= 300 || (head.StatusCode != "" && !strings.HasPrefix(head.StatusCode, "2")) {
		return &midtransError{HTTPStatus: resp.StatusCode, StatusCode: head.StatusCode, Message: head.StatusMessage}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (m Midtrans) CreateDynamicQR(ctx context.Context, c *Credentials, r DynamicQRRequest) (DynamicQR, error) {
	minutes := int(time.Until(r.ExpiresAt).Round(time.Minute) / time.Minute)
	if minutes < 1 {
		minutes = 1
	}
	acquirer := m.Acquirer
	if acquirer == "" {
		acquirer = "gopay"
	}
	in := map[string]any{
		"payment_type":        "qris",
		"transaction_details": map[string]any{"order_id": r.ExternalID, "gross_amount": r.Amount},
		"qris":                map[string]string{"acquirer": acquirer},
		"custom_expiry":       map[string]any{"expiry_duration": minutes, "unit": "minute"},
	}
	h := http.Header{}
	if m.HookBaseURL != "" {
		h.Set("X-Override-Notification", m.WebhookURL(c.AccountID))
	}
	var out struct {
		TransactionID string `json:"transaction_id"`
		QRString      string `json:"qr_string"`
		Actions       []struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"actions"`
	}
	if err := m.call(ctx, c, http.MethodPost, "/v2/charge", in, h, &out); err != nil {
		return DynamicQR{}, err
	}
	qr := DynamicQR{ProviderRef: out.TransactionID, QRString: out.QRString}
	for _, a := range out.Actions {
		if a.Name == "generate-qr-code" {
			qr.QRImageURL = a.URL
		}
	}
	if qr.QRString == "" && qr.QRImageURL == "" {
		return DynamicQR{}, errors.New("midtrans: charge returned no QR")
	}
	return qr, nil
}

func (m Midtrans) CancelDynamicQR(ctx context.Context, c *Credentials, externalID, _ string) error {
	err := m.call(ctx, c, http.MethodPost, "/v2/"+url.PathEscape(externalID)+"/cancel", nil, nil, nil)
	var me *midtransError
	if errors.As(err, &me) && (me.StatusCode == "404" || me.StatusCode == "412") {
		return nil // never charged, already final, or already paid
	}
	if errors.As(err, &me) && me.HTTPStatus == http.StatusForbidden {
		// Some accounts may not cancel QRIS ({"error":"Access denied"}).
		// Retrying cannot help; the QR still expires at custom_expiry and
		// a late payment is recorded as paid_late.
		return ErrCancelNotAllowed
	}
	return err
}

// ErrCancelNotAllowed means the merchant's account may not void QRIS.
var ErrCancelNotAllowed = errors.New("midtrans: account may not cancel QRIS (HTTP 403)")

// TransactionStatus asks Midtrans for one transaction (order id or
// transaction id), as an event, for the gap detector.
func (m Midtrans) TransactionStatus(ctx context.Context, c *Credentials, id string) (WebhookEvent, error) {
	var n midtransNotification
	if err := m.call(ctx, c, http.MethodGet, "/v2/"+url.PathEscape(id)+"/status", nil, nil, &n); err != nil {
		return WebhookEvent{}, err
	}
	return n.event()
}

// CheckKeys looks up a transaction that cannot exist: Midtrans answers
// 404 for a valid key and 401 for a wrong one.
func (m Midtrans) CheckKeys(ctx context.Context, c *Credentials) error {
	err := m.call(ctx, c, http.MethodGet, "/v2/"+ids.New("keycheck")+"/status", nil, nil, nil)
	var me *midtransError
	switch {
	case errors.As(err, &me) && me.StatusCode == "404":
		return nil
	case errors.As(err, &me) && (me.StatusCode == "401" || me.HTTPStatus == http.StatusUnauthorized):
		return ErrBadKeys
	case err == nil:
		return nil
	default:
		return err
	}
}
