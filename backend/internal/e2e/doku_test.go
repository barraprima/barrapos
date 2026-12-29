package e2e

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/barraprima/barrapos/backend/internal/platform/config"
)

type dokuTransport struct{ local http.RoundTripper }

func (d dokuTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Hostname() == "127.0.0.1" || r.URL.Hostname() == "::1" {
		return d.local.RoundTrip(r)
	}
	if r.URL.Host != "api-sandbox.doku.com" {
		return nil, fmt.Errorf("unexpected host %s", r.URL.Host)
	}
	defer r.Body.Close()
	var payload map[string]any
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		return nil, err
	}
	var body string
	switch r.URL.Path {
	case "/authorization/v1/access-token/b2b":
		body = `{"responseCode":"2007300","accessToken":"test","expiresIn":"900"}`
	case "/snap-adapter/b2b/v1.0/qr/qr-mpm-generate":
		body = fmt.Sprintf(`{"responseCode":"2004700","partnerReferenceNo":%q,"referenceNo":"ref1","qrContent":"testQR"}`, payload["partnerReferenceNo"])
	case "/snap-adapter/b2b/v1.0/qr/qr-mpm-query":
		body = fmt.Sprintf(`{"responseCode":"2005100","originalPartnerReferenceNo":%q,"originalReferenceNo":"ref1","serviceCode":"47","latestTransactionStatus":"00","paidTime":%q,"amount":{"currency":"IDR","value":25000}}`, payload["originalPartnerReferenceNo"], time.Now().Format(time.RFC3339))
	default:
		return nil, fmt.Errorf("unexpected endpoint %s", r.URL.Path)
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestDOKU(t *testing.T) {
	// Install before starting workers and restore after all servers stop.
	old := http.DefaultTransport
	http.DefaultTransport = dokuTransport{old}
	t.Cleanup(func() { http.DefaultTransport = old })
	e := setup(t, func(c *config.Config) { c.IntentTTL = time.Minute })
	owner := e.signIn("081255556666", "+6281255556666")
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	outlet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	private := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	acct := e.ops("/businesses/"+biz+"/payment-accounts", map[string]any{"provider": "doku", "environment": "sandbox", "merchant_id": "47435", "doku": map[string]string{
		"client_id": "MCH-1234", "client_secret": "secret-example", "private_key": string(private), "terminal_id": "A01", "postal_code": "12190",
	}})
	var encrypted []byte
	err = e.pool.QueryRow(e.ctx, `select server_key_enc from payments.provider_account where id=$1`, acct["id"]).Scan(&encrypted)
	if err != nil || len(encrypted) == 0 || bytes.Contains(encrypted, []byte("secret-example")) || bytes.Contains(encrypted, []byte("PRIVATE KEY")) || acct["doku"] != nil || acct["key_hint"] != "…1234" {
		t.Fatal("unexpected credential storage or disclosure", err)
	}
	dev, staffTok, _ := e.cashierLogin(owner, base, "Rina", outlet)
	e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 0}, http.StatusCreated)
	phone := e.connect(dev)
	it := e.app(http.MethodPost, "/payment-intents", dev, staffTok, map[string]any{"amount": 25000, "client_request_id": "d1"}, http.StatusCreated)
	if it["qr_string"] != "testQR" {
		t.Fatal(it)
	}
	delivery := phone.delivery(18 * time.Second)
	if delivery["intent_id"] != it["id"] || delivery["method"] != "qris_dynamic" {
		t.Fatal(delivery)
	}
	phone.ack(delivery)
	got := e.app(http.MethodGet, "/payment-intents/"+it["id"].(string), dev, "", nil, http.StatusOK)
	if got["status"] != "paid" {
		t.Fatal(got)
	}
}
