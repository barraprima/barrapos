// Package identity owns portal users: phone OTP sign-in, sessions and
// business memberships (role + outlet scope).
package identity

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
)

const (
	otpTTL         = 5 * time.Minute
	otpMaxAttempts = 5
	otpResendGap   = 60 * time.Second
	otpPerHour     = 5
	sessionTTL     = 30 * 24 * time.Hour
)

// OTPSender delivers a sign-in code (SMS provider to be chosen).
type OTPSender interface {
	SendOTP(ctx context.Context, phone, code string) error
}

// LogSender writes the code to the log. Only for dev.
type LogSender struct{}

func (LogSender) SendOTP(ctx context.Context, phone, code string) error {
	logx.Ctx(ctx).Warn().Str("phone", phone).Str("otp", code).Msg("dev OTP (not sent)")
	return nil
}

// OutletResolver is implemented by the tenant module.
type OutletResolver interface {
	// OutletsInGroups returns outlet IDs of the business in the groups.
	OutletsInGroups(ctx context.Context, businessID string, groupIDs []string) ([]string, error)
	// AllOutlets returns every outlet ID of the business.
	AllOutlets(ctx context.Context, businessID string) ([]string, error)
}

type Service struct {
	onAccess contracts.AccessChangedHandler
	pool     *pgxpool.Pool
	sender   OTPSender
	outlets  OutletResolver
	secret   []byte
	now      func() time.Time
}

func NewService(pool *pgxpool.Pool, sender OTPSender, outlets OutletResolver, secret string) *Service {
	return &Service{pool: pool, sender: sender, outlets: outlets, secret: []byte(secret), now: time.Now}
}

var errTooMany = httpx.NewError(http.StatusTooManyRequests, "too_many_requests", "too many codes requested; try again later")

// NormalizePhone turns 08..., 628... or +628... into +628....
func NormalizePhone(in string) (string, error) {
	p := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(in))
	switch {
	case strings.HasPrefix(p, "+62"):
	case strings.HasPrefix(p, "62"):
		p = "+" + p
	case strings.HasPrefix(p, "08"):
		p = "+62" + p[1:]
	default:
		return "", httpx.BadRequest("phone must be an Indonesian number (08..., 62... or +62...)")
	}
	digits := p[1:]
	for _, r := range digits {
		if r < '0' || r > '9' {
			return "", httpx.BadRequest("phone has invalid characters")
		}
	}
	if len(digits) < 10 || len(digits) > 15 || !strings.HasPrefix(digits, "628") {
		return "", httpx.BadRequest("phone must be a mobile number")
	}
	return p, nil
}

// RequestOTP creates a code and sends it. Limits: one per minute, five
// per hour per phone.
func (s *Service) RequestOTP(ctx context.Context, rawPhone string) error {
	phone, err := NormalizePhone(rawPhone)
	if err != nil {
		return err
	}
	code, err := randomDigits(6)
	if err != nil {
		return err
	}
	now := s.now()
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var lastSent, windowStart time.Time
		var count int
		err := tx.QueryRow(ctx, `select last_sent_at, window_start, window_count from identity.otp where phone = $1 for update`, phone).
			Scan(&lastSent, &windowStart, &count)
		switch {
		case db.IsNoRows(err):
			_, err = tx.Exec(ctx, `insert into identity.otp (phone, code_hash, expires_at, last_sent_at, window_start, window_count)
				values ($1, $2, $3, $4, $4, 1)`, phone, s.hash(phone, code), now.Add(otpTTL), now)
			return err
		case err != nil:
			return err
		}
		if now.Sub(lastSent) < otpResendGap {
			return errTooMany
		}
		if now.Sub(windowStart) > time.Hour {
			windowStart, count = now, 0
		}
		if count >= otpPerHour {
			return errTooMany
		}
		_, err = tx.Exec(ctx, `update identity.otp set code_hash = $2, expires_at = $3, attempts = 0,
			last_sent_at = $4, window_start = $5, window_count = $6 where phone = $1`,
			phone, s.hash(phone, code), now.Add(otpTTL), now, windowStart, count+1)
		return err
	})
	if err != nil {
		return err
	}
	return s.sender.SendOTP(ctx, phone, code)
}

// Session is returned after sign-in. Token is shown once.
type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	UserID    string    `json:"user_id"`
	Phone     string    `json:"phone,omitempty"`
	Email     string    `json:"email,omitempty"`
	NewUser   bool      `json:"new_user"`
}

var errBadCode = httpx.NewError(http.StatusUnauthorized, "invalid_code", "the code is wrong or expired")

// VerifyOTP checks the code, creates the user on first sign-in, and opens
// a session.
func (s *Service) VerifyOTP(ctx context.Context, rawPhone, code string) (Session, error) {
	phone, err := NormalizePhone(rawPhone)
	if err != nil {
		return Session{}, err
	}
	var out Session
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var hash []byte
		var expires time.Time
		var attempts int
		err := tx.QueryRow(ctx, `select code_hash, expires_at, attempts from identity.otp where phone = $1 for update`, phone).
			Scan(&hash, &expires, &attempts)
		if db.IsNoRows(err) {
			return errBadCode
		}
		if err != nil {
			return err
		}
		if attempts >= otpMaxAttempts || s.now().After(expires) {
			return errBadCode
		}
		if !hmac.Equal(hash, s.hash(phone, code)) {
			return errWrongCode // counted below, outside the rolled-back tx
		}
		if _, err := tx.Exec(ctx, `delete from identity.otp where phone = $1`, phone); err != nil {
			return err
		}

		err = tx.QueryRow(ctx, `select id from identity.user_account where phone = $1`, phone).Scan(&out.UserID)
		if db.IsNoRows(err) {
			out.UserID, out.NewUser = ids.New("usr"), true
			_, err = tx.Exec(ctx, `insert into identity.user_account (id, phone) values ($1, $2)`, out.UserID, phone)
		}
		if err != nil {
			return err
		}
		out.Phone = phone
		out.Token, out.ExpiresAt, err = s.openSession(ctx, tx, out.UserID)
		return err
	})
	if errors.Is(err, errWrongCode) {
		_, _ = s.pool.Exec(ctx, `update identity.otp set attempts = attempts + 1 where phone = $1`, phone)
		return Session{}, errBadCode
	}
	return out, err
}

var errWrongCode = errors.New("wrong code")

func (s *Service) openSession(ctx context.Context, tx pgx.Tx, userID string) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, err
	}
	token := "bps_" + base64.RawURLEncoding.EncodeToString(raw)
	exp := s.now().Add(sessionTTL).UTC()
	_, err := tx.Exec(ctx, `insert into identity.session (id, user_id, token_hash, expires_at) values ($1, $2, $3, $4)`,
		ids.New("ses"), userID, tokenHash(token), exp)
	return token, exp, err
}

// Authenticate resolves a session token to a user.
func (s *Service) Authenticate(ctx context.Context, token string) (access.User, error) {
	if !strings.HasPrefix(token, "bps_") {
		return access.User{}, httpx.ErrUnauthorized
	}
	var u access.User
	var sessionID string
	err := s.pool.QueryRow(ctx, `
		select s.id, u.id, coalesce(u.phone, ''), coalesce(u.email, ''), u.name from identity.session s join identity.user_account u on u.id = s.user_id
		where s.token_hash = $1 and s.revoked_at is null and s.expires_at > now()`, tokenHash(token)).Scan(&sessionID, &u.ID, &u.Phone, &u.Email, &u.Name)
	if err != nil {
		return access.User{}, httpx.ErrUnauthorized
	}
	_, _ = s.pool.Exec(ctx, `update identity.session set last_seen_at = now() where id = $1 and last_seen_at < now() - interval '5 minutes'`, sessionID)
	return u, nil
}

// SignOut revokes a session.
func (s *Service) SignOut(ctx context.Context, token string) error {
	sum := sha256.Sum256([]byte(token))
	_, err := s.pool.Exec(ctx, `update identity.session set revoked_at = now() where token_hash = $1 and revoked_at is null`, sum[:])
	return err
}

func (s *Service) hash(phone, code string) []byte {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(phone + ":" + code))
	return m.Sum(nil)
}

func randomDigits(n int) (string, error) {
	b := make([]byte, n)
	for i := range b {
		d, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		b[i] = byte('0' + d.Int64())
	}
	return string(b), nil
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// SetOnAccessChanged subscribes to AccessChanged (staff ends POS sessions).
func (s *Service) SetOnAccessChanged(h contracts.AccessChangedHandler) { s.onAccess = h }
