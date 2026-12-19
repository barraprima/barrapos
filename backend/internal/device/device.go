// Package device owns outlet devices: pairing, credentials and health.
package device

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

const (
	pairingTTL     = 10 * time.Minute
	pairingAlpha   = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O, 1/I
	pairingCodeLen = 8
	issuer         = "barrapos"
)

// Outlet is what this module needs to know about an outlet.
type Outlet struct {
	ID         string
	BusinessID string
}

// OutletLookup is implemented by the tenant module.
type OutletLookup interface {
	LookupOutlet(ctx context.Context, id string) (Outlet, error)
}

type Device struct {
	ID         string `json:"id"`
	BusinessID string `json:"business_id"`
	OutletID   string `json:"outlet_id"`
	Mode       string `json:"mode"`
}

// Claims are the device access token claims.
type Claims struct {
	BusinessID string `json:"bid"`
	OutletID   string `json:"oid"`
	Mode       string `json:"mode"`
	jwt.RegisteredClaims
}

type Service struct {
	pool      *pgxpool.Pool
	outlets   OutletLookup
	secret    []byte
	accessTTL time.Duration
	now       func() time.Time
	onRetired contracts.DeviceRetiredHandler
}

func NewService(pool *pgxpool.Pool, outlets OutletLookup, secret string, accessTTL time.Duration) *Service {
	return &Service{pool: pool, outlets: outlets, secret: []byte(secret), accessTTL: accessTTL, now: time.Now}
}

type Pairing struct {
	Code      string    `json:"code"`
	OutletID  string    `json:"outlet_id"`
	Mode      string    `json:"mode"`
	ExpiresAt time.Time `json:"expires_at"`
}

// CreatePairing makes a single-use code the owner shows to the new device.
// businessID, when set, must own the outlet (portal calls); ops calls pass "".
func (s *Service) CreatePairing(ctx context.Context, businessID, outletID, mode string) (Pairing, error) {
	if mode == "" {
		mode = "cashier"
	}
	if mode != "cashier" && mode != "kitchen" {
		return Pairing{}, httpx.BadRequest("mode must be cashier or kitchen")
	}
	o, err := s.outlets.LookupOutlet(ctx, outletID)
	if err != nil {
		return Pairing{}, err
	}
	if businessID != "" && o.BusinessID != businessID {
		return Pairing{}, httpx.ErrNotFound
	}
	code, err := randomCode()
	if err != nil {
		return Pairing{}, err
	}
	p := Pairing{Code: code, OutletID: o.ID, Mode: mode, ExpiresAt: s.now().Add(pairingTTL).UTC()}
	_, err = s.pool.Exec(ctx, `
		insert into device.pairing (code, business_id, outlet_id, mode, expires_at)
		values ($1, $2, $3, $4, $5)`, p.Code, o.BusinessID, o.ID, p.Mode, p.ExpiresAt)
	return p, err
}

type Paired struct {
	DeviceID     string `json:"device_id"`
	BusinessID   string `json:"business_id"`
	OutletID     string `json:"outlet_id"`
	Mode         string `json:"mode"`
	RefreshToken string `json:"refresh_token"`
}

// Pair uses a pairing code and returns the device's long-lived refresh
// token. Only its hash is stored.
func (s *Service) Pair(ctx context.Context, code, name, installID string) (Paired, error) {
	if name == "" {
		name = "Perangkat"
	}
	refresh, hash, err := newRefreshToken()
	if err != nil {
		return Paired{}, err
	}
	out := Paired{DeviceID: ids.New("dev"), RefreshToken: refresh}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			update device.pairing set used_at = now()
			where code = $1 and used_at is null and expires_at > now()
			returning business_id, outlet_id, mode`, code).Scan(&out.BusinessID, &out.OutletID, &out.Mode)
		if db.IsNoRows(err) {
			return httpx.BadRequest("pairing code is invalid, used or expired")
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			insert into device.device (id, business_id, outlet_id, name, mode, refresh_token_hash, install_id)
			values ($1, $2, $3, $4, $5, $6, nullif($7, ''))`, out.DeviceID, out.BusinessID, out.OutletID, name, out.Mode, hash, installID)
		return err
	})
	return out, err
}

type AccessToken struct {
	AccessToken string    `json:"access_token"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// Refresh exchanges a refresh token for a short-lived access token.
func (s *Service) Refresh(ctx context.Context, refresh string) (AccessToken, error) {
	sum := sha256.Sum256([]byte(refresh))
	var d Device
	err := s.pool.QueryRow(ctx, `
		select id, business_id, outlet_id, mode from device.device
		where refresh_token_hash = $1 and revoked_at is null`, sum[:]).
		Scan(&d.ID, &d.BusinessID, &d.OutletID, &d.Mode)
	if db.IsNoRows(err) {
		return AccessToken{}, httpx.ErrUnauthorized
	}
	if err != nil {
		return AccessToken{}, err
	}
	now := s.now()
	exp := now.Add(s.accessTTL)
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		BusinessID: d.BusinessID, OutletID: d.OutletID, Mode: d.Mode,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: d.ID, Issuer: issuer,
			IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(exp),
		},
	})
	signed, err := tok.SignedString(s.secret)
	if err != nil {
		return AccessToken{}, err
	}
	return AccessToken{AccessToken: signed, ExpiresAt: exp.UTC()}, nil
}

// Authenticate checks an access token and that the device is not revoked.
func (s *Service) Authenticate(ctx context.Context, token string) (Device, error) {
	var c Claims
	_, err := jwt.ParseWithClaims(token, &c, func(t *jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(issuer))
	if err != nil {
		return Device{}, httpx.ErrUnauthorized
	}
	var revoked bool
	err = s.pool.QueryRow(ctx, `select revoked_at is not null from device.device where id = $1`, c.Subject).Scan(&revoked)
	if err != nil || revoked {
		return Device{}, httpx.ErrUnauthorized
	}
	return Device{ID: c.Subject, BusinessID: c.BusinessID, OutletID: c.OutletID, Mode: c.Mode}, nil
}

// AnnounceDevices lists active cashier devices with announcements on.
func (s *Service) AnnounceDevices(ctx context.Context, outletIDs []string) ([]Device, error) {
	rows, err := s.pool.Query(ctx, `
		select id, business_id, outlet_id, mode from device.device
		where outlet_id = any($1) and revoked_at is null and mode = 'cashier' and announce`, outletIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.BusinessID, &d.OutletID, &d.Mode); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Listed is a device as shown in the portal.
type Listed struct {
	ID         string          `json:"id"`
	OutletID   string          `json:"outlet_id"`
	Name       string          `json:"name"`
	Mode       string          `json:"mode"`
	Revoked    bool            `json:"revoked"`
	LastSeenAt *time.Time      `json:"last_seen_at"`
	LastHealth json.RawMessage `json:"last_health,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

// ListDevices lists a business's devices, filtered to outlets (nil = all).
func (s *Service) ListDevices(ctx context.Context, businessID string, outlets []string) ([]Listed, error) {
	rows, err := s.pool.Query(ctx, `
		select id, outlet_id, name, mode, revoked_at is not null, last_seen_at, last_health, created_at
		from device.device where business_id = $1 and ($2::text[] is null or outlet_id = any($2))
		order by created_at`, businessID, outlets)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Listed, error) {
		var d Listed
		err := r.Scan(&d.ID, &d.OutletID, &d.Name, &d.Mode, &d.Revoked, &d.LastSeenAt, &d.LastHealth, &d.CreatedAt)
		return d, err
	})
}

// Name returns a device's display name.
func (s *Service) Name(ctx context.Context, id string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `select name from device.device where id = $1`, id).Scan(&name)
	return name, err
}

// Revoke disables a device. allowed reports whether the caller may manage
// the device's outlet.
func (s *Service) Revoke(ctx context.Context, businessID, deviceID string, allowed func(outletID string) bool) error {
	var outletID string
	err := s.pool.QueryRow(ctx, `select outlet_id from device.device where id = $1 and business_id = $2`, deviceID, businessID).Scan(&outletID)
	if db.IsNoRows(err) || (err == nil && !allowed(outletID)) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update device.device set revoked_at = now() where id = $1 and revoked_at is null`, deviceID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return s.retired(ctx, tx, deviceID, "revoked")
	})
}

// SetOnRetired subscribes to DeviceRetired (staff closes the open shift).
func (s *Service) SetOnRetired(h contracts.DeviceRetiredHandler) { s.onRetired = h }

func (s *Service) retired(ctx context.Context, tx pgx.Tx, deviceID, reason string) error {
	if s.onRetired == nil {
		return nil
	}
	return s.onRetired(ctx, tx, contracts.DeviceRetired{DeviceID: deviceID, Reason: reason})
}

// RecordHealth stores the latest health report from a device.
func (s *Service) RecordHealth(ctx context.Context, deviceID string, report json.RawMessage) error {
	_, err := s.pool.Exec(ctx, `update device.device set last_seen_at = now(), last_health = $2 where id = $1`, deviceID, report)
	return err
}

// Seen marks the device as seen now.
func (s *Service) Seen(ctx context.Context, deviceID string) error {
	_, err := s.pool.Exec(ctx, `update device.device set last_seen_at = now() where id = $1`, deviceID)
	return err
}

func randomCode() (string, error) {
	b := make([]byte, pairingCodeLen)
	max := big.NewInt(int64(len(pairingAlpha)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = pairingAlpha[n.Int64()]
	}
	return string(b), nil
}

func newRefreshToken() (token string, hash []byte, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, fmt.Errorf("random: %w", err)
	}
	token = "drt_" + base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}

// Registered is a device created or reused for an app installation.
type Registered struct {
	DeviceID     string `json:"device_id"`
	BusinessID   string `json:"business_id"`
	OutletID     string `json:"outlet_id"`
	RefreshToken string `json:"refresh_token"`
}

// EnsureForInstall gives an app installation a cashier device at an
// outlet, without a pairing code: used when a cashier logs in with email
// and password (the login is the authorisation). The installation's
// device at that outlet is reused with a new refresh token; a device of
// the same installation at another outlet is revoked.
func (s *Service) EnsureForInstall(ctx context.Context, businessID, outletID, installID, name string) (Registered, error) {
	if installID == "" || len(installID) > 64 {
		return Registered{}, httpx.BadRequest("install_id is required")
	}
	if name == "" {
		name = "HP kasir"
	}
	refresh, hash, err := newRefreshToken()
	if err != nil {
		return Registered{}, err
	}
	out := Registered{BusinessID: businessID, OutletID: outletID, RefreshToken: refresh}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `update device.device set revoked_at = now()
			where install_id = $1 and revoked_at is null and outlet_id <> $2 returning id`, installID, outletID)
		if err != nil {
			return err
		}
		moved, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, id := range moved {
			if err := s.retired(ctx, tx, id, "moved"); err != nil {
				return err
			}
		}
		err = tx.QueryRow(ctx, `update device.device set refresh_token_hash = $3
			where install_id = $1 and outlet_id = $2 and revoked_at is null returning id`,
			installID, outletID, hash).Scan(&out.DeviceID)
		if err == nil {
			return nil
		}
		if !db.IsNoRows(err) {
			return err
		}
		out.DeviceID = ids.New("dev")
		_, err = tx.Exec(ctx, `
			insert into device.device (id, business_id, outlet_id, name, mode, refresh_token_hash, install_id)
			values ($1, $2, $3, $4, 'cashier', $5, $6)`, out.DeviceID, businessID, outletID, name, hash, installID)
		return err
	})
	return out, err
}
