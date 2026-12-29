package payments

import (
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
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type dokuRoundTrip func(*http.Request) (*http.Response, error)

func (f dokuRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDOKURequests(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	c := &Credentials{AccountID: "pac_1", Environment: "sandbox", MerchantID: "47435", DOKU: &DOKUConfig{
		ClientID: "MCH-1", ClientSecret: "test-secret", TerminalID: "A01", PostalCode: "12190",
		PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	}}
	d := NewDOKU()
	ids := map[string]bool{}
	tokens := 0
	query := `{"responseCode":"2005100","originalPartnerReferenceNo":"pin_1","originalReferenceNo":"ref1","serviceCode":"47","latestTransactionStatus":"00","paidTime":"2025-10-02T17:44:19+07:00","amount":{"currency":"IDR","value":"25000.00"}}`
	d.client.Transport = dokuRoundTrip(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		ts := r.Header.Get("X-TIMESTAMP")
		sig, err := base64.StdEncoding.DecodeString(r.Header.Get("X-SIGNATURE"))
		if err != nil || r.Method != "POST" || r.URL.Host != "api-sandbox.doku.com" || !strings.HasSuffix(ts, "+07:00") {
			t.Fatal("invalid SNAP headers")
		}
		var response string
		if r.URL.Path == "/authorization/v1/access-token/b2b" {
			tokens++
			hash := sha256.Sum256([]byte("MCH-1|" + ts))
			if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hash[:], sig) != nil || r.Header.Get("X-CLIENT-KEY") != "MCH-1" || string(body) != `{"grantType":"client_credentials"}` {
				t.Fatal("invalid B2B request")
			}
			response = `{"responseCode":"2007300","accessToken":"token","expiresIn":900}`
		} else {
			mac := hmac.New(sha512.New, []byte("test-secret"))
			fmt.Fprintf(mac, "POST:%s:token:%x:%s", r.URL.Path, sha256.Sum256(body), ts)
			id := r.Header.Get("X-EXTERNAL-ID")
			if !hmac.Equal(sig, mac.Sum(nil)) || r.Header.Get("Authorization") != "Bearer token" || r.Header.Get("CHANNEL-ID") != "H2H" || r.Header.Get("X-PARTNER-ID") != "MCH-1" || id == "" || strings.Trim(id, "0123456789") != "" || ids[id] {
				t.Fatal("invalid signed request")
			}
			ids[id] = true
			var input map[string]any
			if json.Unmarshal(body, &input) != nil || input["merchantId"] != "47435" {
				t.Fatal("missing merchant")
			}
			switch r.URL.Path {
			case "/snap-adapter/b2b/v1.0/qr/qr-mpm-generate":
				if input["terminalId"] != "A01" || input["partnerReferenceNo"] != "pin_1" || input["amount"].(map[string]any)["value"] != "25000.00" || input["additionalInfo"].(map[string]any)["postalCode"] != "12190" || input["validityPeriod"] != "2026-01-01T07:00:00+07:00" {
					t.Fatal(input)
				}
				response = `{"responseCode":"2004700","partnerReferenceNo":"pin_1","referenceNo":"ref1","qrContent":"payload"}`
			case "/snap-adapter/b2b/v1.0/qr/qr-mpm-query":
				if input["originalReferenceNo"] != "ref1" || input["originalPartnerReferenceNo"] != "pin_1" || input["serviceCode"] != "47" {
					t.Fatal(input)
				}
				response = query
			case "/snap-adapter/b2b/v1.0/qr/qr-expire":
				if input["partnerReferenceNo"] != "pin_1" || input["referenceNo"] != "ref1" {
					t.Fatal(input)
				}
				response = `{"responseCode":"2000000","partnerReferenceNo":"pin_1","referenceNo":"ref1"}`
			default:
				t.Fatal(r.URL.Path)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	ctx := t.Context()
	qr, err := d.CreateDynamicQR(ctx, c, DynamicQRRequest{ExternalID: "pin_1", Amount: 25000, ExpiresAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil || qr.ProviderRef != "ref1" || qr.QRString != "payload" {
		t.Fatal(qr, err)
	}
	ev, _, err := d.query(ctx, c, "pin_1", "ref1", 25000)
	if err != nil || ev.Payment == nil || ev.Payment.Amount != 25000 {
		t.Fatal(ev, err)
	}
	if err := d.CancelDynamicQR(ctx, c, "pin_1", "ref1"); err != nil {
		t.Fatal(err)
	}
	if tokens != 1 {
		t.Fatal("token not reused")
	}
	original := query
	for from, to := range map[string]string{"pin_1": "pin_2", "ref1": "ref2", "25000.00": "25001.00", "IDR": "USD", "2005100": "4005100", "2025": "invalid"} {
		query = strings.Replace(original, from, to, 1)
		if _, _, err := d.query(ctx, c, "pin_1", "ref1", 25000); err == nil {
			t.Errorf("accepted invalid %s", from)
		}
	}
	query = strings.Replace(original, `"00"`, `"03"`, 1)
	if ev, _, err := d.query(ctx, c, "pin_1", "ref1", 25000); err != nil || ev.Payment != nil {
		t.Fatal("pending treated as paid or invalid", err)
	}
}

func TestDOKURejectsUntrustedInput(t *testing.T) {
	d := NewDOKU()
	if _, ok := any(d).(WebhookVerifier); ok {
		t.Fatal("query results must not be publicly writable")
	}
	if _, err := d.request(t.Context(), &Credentials{Environment: "invalid"}, "/", nil); err == nil {
		t.Fatal("invalid environment accepted")
	}
	if _, err := (&DOKUConfig{PrivateKey: "invalid"}).signingKey(); err == nil {
		t.Fatal("invalid key accepted")
	}
}
