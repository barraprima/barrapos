package payments

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/secretbox"
)

// Account is a merchant's aggregator account. The Server Key is stored
// encrypted and never returned.
type Account struct {
	ID              string    `json:"id"`
	BusinessID      string    `json:"business_id"`
	OutletID        string    `json:"outlet_id,omitempty"`
	Provider        string    `json:"provider"`
	Environment     string    `json:"environment"`
	MerchantID      string    `json:"merchant_id"`
	KeyHint         string    `json:"key_hint"`
	HasSignatureKey bool      `json:"has_signature_key"`
	NotificationURL string    `json:"notification_url,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// WebhookURLer is implemented by providers whose notification URL the
// owner sets in the aggregator's dashboard.
type WebhookURLer interface {
	WebhookURL(accountID string) string
}

type Accounts struct {
	pool      *pgxpool.Pool
	box       *secretbox.Box
	providers Registry
	outlets   OutletLookup
}

func NewAccounts(pool *pgxpool.Pool, box *secretbox.Box, providers Registry, outlets OutletLookup) *Accounts {
	return &Accounts{pool: pool, box: box, providers: providers, outlets: outlets}
}

type NewAccount struct {
	DOKU        *DOKUConfig `json:"doku"`
	Provider    string      `json:"provider"`
	Environment string      `json:"environment"`
	MerchantID  string      `json:"merchant_id"`
	ServerKey   string      `json:"server_key"`
	// SignatureSecretKey verifies Midtrans notifications (Settings >
	// Access Keys). Optional for accounts that sign with the Server Key.
	SignatureSecretKey string `json:"signature_secret_key"`
	OutletID           string `json:"outlet_id"`
}

// Connect checks the keys with the aggregator and saves the account.
// Without outlet_id it is the business account, used by central outlets;
// with outlet_id it belongs to one own-account outlet.
func (s *Accounts) Connect(ctx context.Context, businessID string, in NewAccount) (Account, error) {
	p, ok := s.providers[in.Provider]
	if !ok || !p.NeedsAccount() {
		return Account{}, httpx.BadRequest("unknown provider")
	}
	in.ServerKey = strings.TrimSpace(in.ServerKey)
	if in.Environment != "sandbox" && in.Environment != "production" {
		return Account{}, httpx.BadRequest("environment must be sandbox or production")
	}
	if in.Provider == "doku" {
		if in.DOKU == nil || in.ServerKey != "" || in.SignatureSecretKey != "" {
			return Account{}, httpx.BadRequest("supply doku credentials only")
		}
	} else if len(in.ServerKey) < 10 || len(in.ServerKey) > 200 {
		return Account{}, httpx.BadRequest("server_key is required")
	}
	if in.OutletID != "" {
		o, err := s.outlets.LookupPaymentOutlet(ctx, in.OutletID)
		if err != nil || o.BusinessID != businessID {
			return Account{}, httpx.BadRequest("outlet_id must be an outlet of this business")
		}
		if o.SettlementMode != "own_account" {
			return Account{}, httpx.BadRequest("only an own-account outlet has its own payment account")
		}
	}
	a := Account{ID: ids.New("pac"), BusinessID: businessID, OutletID: in.OutletID, Provider: in.Provider,
		Environment: in.Environment, MerchantID: strings.TrimSpace(in.MerchantID), KeyHint: hint(in.ServerKey)}
	creds := &Credentials{AccountID: a.ID, Environment: a.Environment, MerchantID: a.MerchantID, ServerKey: in.ServerKey, DOKU: in.DOKU}
	if kc, ok := p.(KeyChecker); ok {
		if err := kc.CheckKeys(ctx, creds); err != nil {
			if errors.Is(err, ErrBadKeys) {
				return Account{}, httpx.NewError(http.StatusUnprocessableEntity, "bad_keys", "invalid provider credentials or configuration for "+in.Environment)
			}
			logx.Ctx(ctx).Error().Err(err).Msg("provider key check failed")
			return Account{}, httpx.NewError(http.StatusBadGateway, "provider_unavailable", "could not reach the provider to check the key; try again")
		}
	}
	key := []byte(in.ServerKey)
	if in.Provider == "doku" {
		a.KeyHint = hint(in.DOKU.ClientID)
		encoded, err := json.Marshal(in.DOKU)
		if err != nil {
			return Account{}, err
		}
		key = encoded
	}
	sealed, err := s.box.Seal(key, []byte(a.ID))
	if err != nil {
		return Account{}, err
	}
	sigSealed, err := s.sealSignature(a.ID, in.SignatureSecretKey)
	if err != nil {
		return Account{}, err
	}
	a.HasSignatureKey = sigSealed != nil
	err = s.pool.QueryRow(ctx, `
		insert into payments.provider_account (id, business_id, outlet_id, provider, environment, merchant_id, server_key_enc, key_hint, signature_key_enc)
		values ($1, $2, nullif($3, ''), $4, $5, $6, $7, $8, $9) returning created_at`,
		a.ID, a.BusinessID, a.OutletID, a.Provider, a.Environment, a.MerchantID, sealed, a.KeyHint, sigSealed).Scan(&a.CreatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Account{}, httpx.NewError(http.StatusConflict, "conflict", "a payment account is already connected here; disconnect it first")
	}
	if err != nil {
		return Account{}, err
	}
	s.decorate(&a)
	return a, nil
}

func sigAAD(id string) []byte { return []byte(id + ":signature") }

func (s *Accounts) sealSignature(id, key string) ([]byte, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, nil
	}
	if len(key) > 200 {
		return nil, httpx.BadRequest("signature_secret_key is too long")
	}
	return s.box.Seal([]byte(key), sigAAD(id))
}

// SetSignatureKey stores or replaces the notification signature key.
func (s *Accounts) SetSignatureKey(ctx context.Context, businessID, id, key string) error {
	if strings.TrimSpace(key) == "" {
		return httpx.BadRequest("signature_secret_key is required")
	}
	sealed, err := s.sealSignature(id, key)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `update payments.provider_account set signature_key_enc = $3
		where id = $1 and business_id = $2 and provider <> 'doku' and disabled_at is null`, id, businessID, sealed)
	if err == nil && tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return err
}

func hint(key string) string {
	if len(key) <= 4 {
		return "****"
	}
	return "…" + key[len(key)-4:]
}

func (s *Accounts) decorate(a *Account) {
	if u, ok := s.providers[a.Provider].(WebhookURLer); ok {
		a.NotificationURL = u.WebhookURL(a.ID)
	}
}

func (s *Accounts) List(ctx context.Context, businessID string) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `
		select id, business_id, coalesce(outlet_id, ''), provider, environment, merchant_id, key_hint, signature_key_enc is not null, created_at
		from payments.provider_account where business_id = $1 and disabled_at is null order by created_at`, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.BusinessID, &a.OutletID, &a.Provider, &a.Environment, &a.MerchantID, &a.KeyHint, &a.HasSignatureKey, &a.CreatedAt); err != nil {
			return nil, err
		}
		s.decorate(&a)
		out = append(out, a)
	}
	return out, rows.Err()
}

// Disconnect stops new QRs on the account. Webhooks for it are still
// accepted: a payment already made must still be recorded.
func (s *Accounts) Disconnect(ctx context.Context, businessID, id string) error {
	tag, err := s.pool.Exec(ctx, `update payments.provider_account set disabled_at = now()
		where id = $1 and business_id = $2 and disabled_at is null`, id, businessID)
	if err == nil && tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return err
}

// Credentials loads and decrypts an account, disabled or not.
func (s *Accounts) Credentials(ctx context.Context, provider, id string) (*Credentials, string, error) {
	var (
		businessID string
		sealed     []byte
		sigSealed  []byte
		c          = &Credentials{AccountID: id}
	)
	err := s.pool.QueryRow(ctx, `select business_id, environment, merchant_id, server_key_enc, signature_key_enc
		from payments.provider_account where id = $1 and provider = $2`, id, provider).
		Scan(&businessID, &c.Environment, &c.MerchantID, &sealed, &sigSealed)
	if err != nil {
		return nil, "", err
	}
	key, err := s.box.Open(sealed, []byte(id))
	if err != nil {
		return nil, "", err
	}
	if provider == "doku" {
		if err := json.Unmarshal(key, &c.DOKU); err != nil {
			return nil, "", err
		}
	} else {
		c.ServerKey = string(key)
	}
	if sigSealed != nil {
		sig, err := s.box.Open(sigSealed, sigAAD(id))
		if err != nil {
			return nil, "", err
		}
		c.SignatureKey = string(sig)
	}
	return c, businessID, nil
}

// ForOutlet picks the active account that takes payments for an outlet:
// the outlet's own account, else the business account for a central
// outlet. ok is false when none is connected.
func (s *Accounts) ForOutlet(ctx context.Context, businessID, outletID string) (provider string, c *Credentials, ok bool, err error) {
	o, err := s.outlets.LookupPaymentOutlet(ctx, outletID)
	if err != nil {
		return "", nil, false, err
	}
	var id string
	err = s.pool.QueryRow(ctx, `
		select id, provider from payments.provider_account
		where business_id = $1 and disabled_at is null
		  and (outlet_id = $2 or (outlet_id is null and $3 = 'central'))
		order by outlet_id nulls last limit 1`, businessID, outletID, o.SettlementMode).Scan(&id, &provider)
	if db.IsNoRows(err) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	c, _, err = s.Credentials(ctx, provider, id)
	return provider, c, err == nil, err
}

// RegisterOps adds the routes our team uses to connect a business's
// payment account. Owners never handle provider keys: the portal only
// shows whether QRIS is active (see RegisterStatus).
func (s *Accounts) RegisterOps(g *echo.Group) {
	g.GET("/businesses/:business_id/payment-accounts", func(c echo.Context) error {
		out, err := s.List(c.Request().Context(), c.Param("business_id"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"items": out})
	})
	g.POST("/businesses/:business_id/payment-accounts", func(c echo.Context) error {
		var in NewAccount
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		a, err := s.Connect(c.Request().Context(), c.Param("business_id"), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, a)
	})
	g.PUT("/businesses/:business_id/payment-accounts/:id/signature-key", func(c echo.Context) error {
		var in struct {
			Key string `json:"signature_secret_key"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.SetSignatureKey(c.Request().Context(), c.Param("business_id"), c.Param("id"), in.Key); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.DELETE("/businesses/:business_id/payment-accounts/:id", func(c echo.Context) error {
		if err := s.Disconnect(c.Request().Context(), c.Param("business_id"), c.Param("id")); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
}

// QRISStatus is what the portal shows: provider-neutral, no keys.
type QRISStatus struct {
	Methods map[string]Methods `json:"methods"`
	Sandbox bool               `json:"sandbox"`
	// BusinessReady: dynamic QRIS works at central-settlement outlets.
	BusinessReady bool `json:"business_ready"`
	// ReadyOutlets: own-account outlets whose QRIS works.
	ReadyOutlets []string      `json:"ready_outlet_ids"`
	Stickers     []StickerQRIS `json:"stickers"`
}

type StickerQRIS struct {
	ID                string   `json:"id"`
	Label             string   `json:"label"`
	Scope             string   `json:"scope"`
	OutletID          string   `json:"outlet_id,omitempty"`
	AnnounceOutletIDs []string `json:"announce_outlet_ids"`
}

// RegisterStatus adds GET /qris (portal, any manager role).
func (s *Intents) RegisterStatus(g *echo.Group, qrs *StaticQRs) {
	accounts := s.accounts
	g.PUT("/outlets/:outlet_id/payment-methods", s.saveMethods)
	g.GET("/qris", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.MustScope(ctx)
		if err != nil {
			return err
		}
		list, err := accounts.List(ctx, sc.BusinessID)
		if err != nil {
			return err
		}
		st := QRISStatus{Methods: map[string]Methods{}, Sandbox: s.fallback == "sandbox", ReadyOutlets: []string{}, Stickers: []StickerQRIS{}}
		rows, err := s.pool.Query(ctx, `select outlet_id,cash,qris_dynamic,revision from payments.outlet_methods where business_id=$1`, sc.BusinessID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			var m Methods
			if err := rows.Scan(&id, &m.Cash, &m.Dynamic, &m.Revision); err != nil {
				return err
			}
			if sc.Allows(id) {
				st.Methods[id] = m
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, a := range list {
			if _, ok := s.providers[a.Provider].(DynamicQRProvider); !ok || (a.OutletID != "" && !sc.Allows(a.OutletID)) {
				continue
			}
			if a.OutletID == "" {
				st.BusinessReady = true
			} else {
				st.ReadyOutlets = append(st.ReadyOutlets, a.OutletID)
			}
		}
		stickers, err := qrs.List(ctx, sc.BusinessID)
		if err != nil {
			return err
		}
		for _, q := range stickers {
			if q.Scope == "outlet" && !sc.Allows(q.OutletID) {
				continue
			}
			if !sc.IsAdmin() && q.Scope == "business" {
				var visible []string
				for _, target := range q.AnnounceOutletIDs {
					if sc.Allows(target) {
						visible = append(visible, target)
					}
				}
				if len(visible) == 0 {
					continue
				}
				q.AnnounceOutletIDs = visible
			}
			st.Stickers = append(st.Stickers, StickerQRIS{ID: q.ID, Label: q.ProviderQRRef, Scope: q.Scope, OutletID: q.OutletID, AnnounceOutletIDs: q.AnnounceOutletIDs})
		}
		return c.JSON(http.StatusOK, st)
	})
}
