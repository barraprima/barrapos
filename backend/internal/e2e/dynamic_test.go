package e2e

import (
	"net/http"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/barraprima/barrapos/backend/internal/payments"
)

func paidIntent(eventID, txID, intentID string, amount int64) map[string]any {
	return map[string]any{"event_id": eventID, "type": "payment.paid", "tx_id": txID, "external_id": intentID,
		"amount": amount, "issuer": "GoPay", "paid_at": time.Now().UTC()}
}

func TestDynamicQRIS(t *testing.T) {
	e := setup(t)
	owner := e.signIn("081233334444", "+6281233334444")
	biz := e.call(http.MethodPost, "/v1/portal/businesses", owner, map[string]string{"name": "Kopi Senja"}, http.StatusCreated)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	tebet := e.call(http.MethodPost, base+"/outlets", owner, map[string]string{"name": "Tebet"}, http.StatusCreated)["id"].(string)
	rina := e.call(http.MethodPost, base+"/staff", owner, map[string]any{"name": "Rina", "pin": "1234", "outlet_ids": []string{tebet}}, http.StatusCreated)["id"].(string)
	dev := e.pairPortal(owner, base, tebet)
	if me := e.app(http.MethodGet, "/me", dev, "", nil, http.StatusOK); me["outlet_name"] != "Tebet" || me["business_name"] != "Kopi Senja" {
		t.Fatalf("me %v", me)
	}
	staffTok := e.app(http.MethodPost, "/staff/sign-in", dev, "", map[string]string{"member_id": rina, "pin": "1234"}, http.StatusOK)["staff_token"].(string)

	e.app(http.MethodPost, "/payment-intents", dev, staffTok, map[string]any{"amount": 25000, "client_request_id": "i0"}, http.StatusConflict) // no shift
	shift := e.app(http.MethodPost, "/shifts/open", dev, staffTok, map[string]any{"opening_cash": 0}, http.StatusCreated)["id"].(string)
	phone := e.connect(dev)

	t.Run("intent is idempotent and paying it announces with the intent id", func(t *testing.T) {
		it := e.app(http.MethodPost, "/payment-intents", dev, staffTok, map[string]any{"amount": 25000, "note": "Meja 4", "client_request_id": "i1"}, http.StatusCreated)
		again := e.app(http.MethodPost, "/payment-intents", dev, staffTok, map[string]any{"amount": 25000, "client_request_id": "i1"}, http.StatusCreated)
		if it["id"] != again["id"] || it["qr_string"] == "" || it["status"] != "pending" {
			t.Fatalf("intent %v / retry %v", it, again)
		}
		e.webhook(paidIntent("evt-d1", "tx-d1", it["id"].(string), 25000), true)
		d := phone.delivery(5 * time.Second)
		if d["intent_id"] != it["id"] || d["method"] != "qris_dynamic" {
			t.Fatalf("delivery %v", d)
		}
		phone.ack(d)
		got := e.app(http.MethodGet, "/payment-intents/"+it["id"].(string), dev, "", nil, http.StatusOK)
		if got["status"] != "paid" || got["payment_id"] == "" {
			t.Fatalf("intent after payment %v", got)
		}
		var entryShift, entryMember, note string
		_ = e.pool.QueryRow(e.ctx, `select shift_id, member_id, note from ledger.entry where payment_id = $1`, got["payment_id"]).Scan(&entryShift, &entryMember, &note)
		if entryShift != shift || entryMember != rina || note != "Meja 4" {
			t.Fatalf("ledger entry shift=%s member=%s note=%q", entryShift, entryMember, note)
		}
	})

	t.Run("cancelled intent that still gets paid is paid_late and still announced", func(t *testing.T) {
		it := e.app(http.MethodPost, "/payment-intents", dev, staffTok, map[string]any{"amount": 15000, "client_request_id": "i2"}, http.StatusCreated)
		e.app(http.MethodPost, "/payment-intents/"+it["id"].(string)+"/cancel", dev, "", nil, http.StatusOK)
		e.webhook(paidIntent("evt-d2", "tx-d2", it["id"].(string), 15000), true)
		phone.ack(phone.delivery(5 * time.Second))
		got := e.app(http.MethodGet, "/payment-intents/"+it["id"].(string), dev, "", nil, http.StatusOK)
		if got["status"] != "paid_late" {
			t.Fatalf("status %v, want paid_late", got["status"])
		}
	})

	t.Run("unpaid intent expires", func(t *testing.T) {
		it := e.app(http.MethodPost, "/payment-intents", dev, staffTok, map[string]any{"amount": 9000, "client_request_id": "i3"}, http.StatusCreated)
		time.Sleep(2500 * time.Millisecond)
		w := payments.NewExpireIntentsWorker(e.pool)
		if err := w.Work(e.ctx, &river.Job[payments.ExpireIntentsArgs]{JobRow: &rivertype.JobRow{ID: 1, Kind: "payments.expire_intents"}}); err != nil {
			t.Fatal(err)
		}
		got := e.app(http.MethodGet, "/payment-intents/"+it["id"].(string), dev, "", nil, http.StatusOK)
		if got["status"] != "expired" {
			t.Fatalf("status %v, want expired", got["status"])
		}
	})

	t.Run("another device cannot read the intent", func(t *testing.T) {
		other := e.pairPortal(owner, base, tebet)
		var id string
		_ = e.pool.QueryRow(e.ctx, `select id from payments.payment_intent limit 1`).Scan(&id)
		e.app(http.MethodGet, "/payment-intents/"+id, other, "", nil, http.StatusNotFound)
	})
}
