package payments

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	dokuTokenPath = "/authorization/v1/access-token/b2b"
	dokuQRPath    = "/snap-adapter/b2b/v1.0/qr/"
)

var (
	jakarta         = time.FixedZone("WIB", 7*3600)
	externalIDLimit = new(big.Int).Exp(big.NewInt(10), big.NewInt(24), nil)
	successCode     = regexp.MustCompile(`^200[0-9]{2}00$`)
)

type DOKUConfig struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
	PrivateKey   string `json:"private_key"`
	TerminalID   string `json:"terminal_id"`
	PostalCode   string `json:"postal_code"`
}

func (k *DOKUConfig) signingKey() (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(k.PrivateKey))
	if block == nil {
		return nil, ErrBadKeys
	}
	var key *rsa.PrivateKey
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, _ = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		v, _ := x509.ParsePKCS8PrivateKey(block.Bytes)
		key, _ = v.(*rsa.PrivateKey)
	}
	if key == nil || key.N.BitLen() < 2048 {
		return nil, ErrBadKeys
	}
	return key, nil
}

var terminalPattern = regexp.MustCompile("^[A-Za-z0-9]{3,16}$")
var postalPattern = regexp.MustCompile("^[0-9]{5}$")

// DOKU uses merchant credentials for both B2B token requests and SNAP QRIS.
type DOKU struct {
	client *http.Client
	tokens sync.Map // immutable provider account ID -> dokuToken
}
type dokuToken struct {
	value string
	until time.Time
}

func NewDOKU() *DOKU {
	return &DOKU{client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (*DOKU) Name() string       { return "doku" }
func (*DOKU) NeedsAccount() bool { return true }

func (d *DOKU) CheckKeys(ctx context.Context, c *Credentials) error {
	if c == nil || c.DOKU == nil || c.MerchantID == "" || len(c.MerchantID) > 64 {
		return ErrBadKeys
	}
	k := c.DOKU
	if strings.TrimSpace(k.ClientID) == "" || strings.ContainsAny(k.ClientID, " \r\n\t") || strings.TrimSpace(k.ClientSecret) == "" || !terminalPattern.MatchString(k.TerminalID) || !postalPattern.MatchString(k.PostalCode) {
		return ErrBadKeys
	}
	_, err := d.fetchToken(ctx, c)
	return err
}

func (d *DOKU) request(ctx context.Context, c *Credentials, path string, body []byte) (*http.Request, error) {
	var host string
	switch c.Environment {
	case "sandbox":
		host = "https://api-sandbox.doku.com"
	case "production":
		host = "https://api.doku.com"
	default:
		return nil, ErrBadKeys
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, host+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-TIMESTAMP", time.Now().In(jakarta).Format(time.RFC3339))
	return req, nil
}

func (d *DOKU) send(req *http.Request) ([]byte, error) {
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return nil, ErrBadKeys
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("DOKU %s HTTP %d", req.URL.Path, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var result struct{ ResponseCode string }
	if json.Unmarshal(data, &result) != nil || !successCode.MatchString(result.ResponseCode) {
		return nil, errors.New("DOKU rejected request or returned invalid response")
	}
	return data, nil
}

func (d *DOKU) fetchToken(ctx context.Context, c *Credentials) (dokuToken, error) {
	k := c.DOKU
	key, err := k.signingKey()
	if err != nil {
		return dokuToken{}, err
	}
	req, err := d.request(ctx, c, dokuTokenPath, []byte(`{"grantType":"client_credentials"}`))
	if err != nil {
		return dokuToken{}, err
	}
	digest := sha256.Sum256([]byte(k.ClientID + "|" + req.Header.Get("X-TIMESTAMP")))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		return dokuToken{}, err
	}
	req.Header.Set("X-CLIENT-KEY", k.ClientID)
	req.Header.Set("X-SIGNATURE", base64.StdEncoding.EncodeToString(signature))
	data, err := d.send(req)
	if err != nil {
		return dokuToken{}, err
	}
	var out struct {
		ResponseCode, AccessToken string
		ExpiresIn                 json.Number
	}
	if json.Unmarshal(data, &out) != nil || out.ResponseCode != "2007300" || out.AccessToken == "" {
		return dokuToken{}, ErrBadKeys
	}
	ttl, _ := out.ExpiresIn.Int64()
	return dokuToken{out.AccessToken, time.Now().Add(time.Duration(min(ttl, 900)-30) * time.Second)}, nil
}

func (d *DOKU) post(ctx context.Context, c *Credentials, operation string, payload any) ([]byte, error) {
	if c == nil || c.DOKU == nil || c.AccountID == "" {
		return nil, ErrBadKeys
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	cached, _ := d.tokens.Load(c.AccountID)
	token, _ := cached.(dokuToken)
	if time.Now().After(token.until) {
		token, err = d.fetchToken(ctx, c)
		if err != nil {
			return nil, err
		}
		d.tokens.Store(c.AccountID, token)
	}
	path := dokuQRPath + operation
	req, err := d.request(ctx, c, path, body)
	if err != nil {
		return nil, err
	}
	id, err := rand.Int(rand.Reader, externalIDLimit)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha512.New, []byte(c.DOKU.ClientSecret))
	fmt.Fprintf(mac, "POST:%s:%s:%x:%s", path, token.value, sha256.Sum256(body), req.Header.Get("X-TIMESTAMP"))
	req.Header.Set("Authorization", "Bearer "+token.value)
	req.Header.Set("CHANNEL-ID", "H2H")
	req.Header.Set("X-PARTNER-ID", c.DOKU.ClientID)
	req.Header.Set("X-EXTERNAL-ID", id.String())
	req.Header.Set("X-SIGNATURE", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	data, err := d.send(req)
	if errors.Is(err, ErrBadKeys) {
		d.tokens.CompareAndDelete(c.AccountID, token)
	}
	return data, err
}

func (d *DOKU) CreateDynamicQR(ctx context.Context, c *Credentials, r DynamicQRRequest) (DynamicQR, error) {
	if c == nil || c.DOKU == nil {
		return DynamicQR{}, ErrBadKeys
	}
	data, err := d.post(ctx, c, "qr-mpm-generate", map[string]any{
		"partnerReferenceNo": r.ExternalID, "merchantId": c.MerchantID, "terminalId": c.DOKU.TerminalID,
		"amount":         map[string]string{"value": fmt.Sprintf("%d.00", r.Amount), "currency": "IDR"},
		"validityPeriod": r.ExpiresAt.In(jakarta).Format(time.RFC3339),
		"additionalInfo": map[string]string{"postalCode": c.DOKU.PostalCode, "feeType": "1"},
	})
	if err != nil {
		return DynamicQR{}, err
	}
	var out struct{ ResponseCode, ReferenceNo, PartnerReferenceNo, QRContent string }
	if json.Unmarshal(data, &out) != nil || out.ResponseCode != "2004700" || out.ReferenceNo == "" || out.PartnerReferenceNo != r.ExternalID || out.QRContent == "" {
		return DynamicQR{}, errors.New("invalid DOKU QRIS response")
	}
	return DynamicQR{ProviderRef: out.ReferenceNo, QRString: out.QRContent}, nil
}

func (d *DOKU) CancelDynamicQR(ctx context.Context, c *Credentials, id, ref string) error {
	if c == nil {
		return ErrBadKeys
	}
	data, err := d.post(ctx, c, "qr-expire", map[string]string{"partnerReferenceNo": id, "referenceNo": ref, "merchantId": c.MerchantID})
	if err != nil {
		return err
	}
	var out struct{ ReferenceNo, PartnerReferenceNo string }
	if json.Unmarshal(data, &out) != nil || out.ReferenceNo != ref || out.PartnerReferenceNo != id {
		return errors.New("DOKU cancellation does not match intent")
	}
	return nil
}

// Only the authenticated query response enters the payment pipeline.
// DOKU does not implement WebhookVerifier, so HTTP callers cannot submit it.
func (*DOKU) ParseWebhook(data []byte) (WebhookEvent, error) {
	var r struct {
		ResponseCode, ServiceCode  string
		OriginalReferenceNo        string
		OriginalPartnerReferenceNo string
		LatestTransactionStatus    string
		PaidTime                   string
		Amount                     struct {
			Value    json.Number
			Currency string
		}
		AdditionalInfo struct{ IssuerName string }
	}
	if json.Unmarshal(data, &r) != nil || r.ResponseCode != "2005100" || r.ServiceCode != "47" || r.OriginalReferenceNo == "" || r.OriginalPartnerReferenceNo == "" || r.LatestTransactionStatus == "" {
		return WebhookEvent{}, errors.New("invalid DOKU query response")
	}
	if r.LatestTransactionStatus != "00" {
		return WebhookEvent{Kind: "payment.unconfirmed"}, nil
	}
	amount, err := strconv.ParseInt(strings.TrimSuffix(r.Amount.Value.String(), ".00"), 10, 64)
	if err != nil || amount <= 0 || r.Amount.Currency != "IDR" {
		return WebhookEvent{}, errors.New("invalid DOKU payment amount")
	}
	paidAt, err := time.Parse(time.RFC3339, r.PaidTime)
	if err != nil {
		return WebhookEvent{}, errors.New("invalid DOKU payment time")
	}
	return WebhookEvent{EventID: r.OriginalReferenceNo, Kind: KindPaymentPaid, Payment: &PaidPayment{ProviderTxID: r.OriginalReferenceNo, IntentID: r.OriginalPartnerReferenceNo, Amount: amount, PaidAt: paidAt, Issuer: r.AdditionalInfo.IssuerName}}, nil
}
