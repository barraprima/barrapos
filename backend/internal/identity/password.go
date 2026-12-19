package identity

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/argon2"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/barraprima/barrapos/backend/internal/platform/logx"
)

const (
	minPasswordLen   = 8
	maxLoginFailures = 5
	loginLockFor     = 5 * time.Minute
)

var (
	errLogin       = httpx.NewError(http.StatusUnauthorized, "invalid_login", "wrong email or password")
	errLoginLocked = httpx.NewError(http.StatusTooManyRequests, "login_locked", "too many wrong passwords; wait 5 minutes")
	errEmailTaken  = httpx.NewError(http.StatusConflict, "email_taken", "an account with this email already exists")
)

// NormalizeEmail lowercases and trims; it rejects what is not an address.
func NormalizeEmail(in string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(in))
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || !strings.Contains(e, "@") {
		return "", httpx.BadRequest("email is not valid")
	}
	return e, nil
}

func checkPassword(pw string) error {
	if len(pw) < minPasswordLen {
		return httpx.BadRequest("password must be at least 8 characters")
	}
	if len(pw) > 200 {
		return httpx.BadRequest("password is too long")
	}
	return nil
}

func hashPassword(pw string) (salt, hash []byte, err error) {
	salt = make([]byte, 16)
	if _, err = rand.Read(salt); err != nil {
		return nil, nil, err
	}
	return salt, passwordHash(pw, salt), nil
}

func passwordHash(pw string, salt []byte) []byte {
	return argon2.IDKey([]byte(pw), salt, 1, 32*1024, 2, 32)
}

type SignUp struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// SignUpOwner creates an account with email and password and opens a
// session. The account owns nothing until it creates a business.
func (s *Service) SignUpOwner(ctx context.Context, in SignUp) (Session, error) {
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return Session{}, err
	}
	if err := checkPassword(in.Password); err != nil {
		return Session{}, err
	}
	salt, hash, err := hashPassword(in.Password)
	if err != nil {
		return Session{}, err
	}
	out := Session{UserID: ids.New("usr"), Email: email, NewUser: true}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into identity.user_account (id, email, name, password_hash, password_salt) values ($1, $2, $3, $4, $5)`,
			out.UserID, email, strings.TrimSpace(in.Name), hash, salt)
		if isUnique(err) {
			return errEmailTaken
		}
		if err != nil {
			return err
		}
		out.Token, out.ExpiresAt, err = s.openSession(ctx, tx, out.UserID)
		return err
	})
	return out, err
}

// LoginPassword checks email and password and opens a portal session.
func (s *Service) LoginPassword(ctx context.Context, rawEmail, password string) (Session, error) {
	userID, _, err := s.CheckPassword(ctx, rawEmail, password)
	if err != nil {
		return Session{}, err
	}
	out := Session{UserID: userID, Email: strings.ToLower(strings.TrimSpace(rawEmail))}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		out.Token, out.ExpiresAt, err = s.openSession(ctx, tx, out.UserID)
		return err
	})
	return out, err
}

// CheckPassword verifies an account's email and password, for the portal
// and the POS alike. Five wrong passwords lock the email for 5 minutes.
func (s *Service) CheckPassword(ctx context.Context, rawEmail, password string) (userID, name string, err error) {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if email == "" || password == "" {
		return "", "", httpx.BadRequest("email and password are required")
	}
	var lockedUntil *time.Time
	_ = s.pool.QueryRow(ctx, `select locked_until from identity.login_lock where email = $1`, email).Scan(&lockedUntil)
	if lockedUntil != nil && s.now().Before(*lockedUntil) {
		return "", "", errLoginLocked
	}
	var hash, salt []byte
	err = s.pool.QueryRow(ctx, `select id, name, password_hash, password_salt from identity.user_account
		where lower(email) = $1 and password_hash is not null`, email).Scan(&userID, &name, &hash, &salt)
	if err != nil {
		salt, hash = make([]byte, 16), nil // same work for unknown emails
	}
	if err != nil || subtle.ConstantTimeCompare(hash, passwordHash(password, salt)) != 1 {
		var failures int
		_ = s.pool.QueryRow(ctx, `
			insert into identity.login_lock (email, failures) values ($1, 1)
			on conflict (email) do update set failures = identity.login_lock.failures + 1
			returning failures`, email).Scan(&failures)
		if failures >= maxLoginFailures {
			_, _ = s.pool.Exec(ctx, `update identity.login_lock set failures = 0, locked_until = $2 where email = $1`, email, s.now().Add(loginLockFor))
			logx.Ctx(ctx).Warn().Msg("login locked after repeated failures")
		}
		return "", "", errLogin
	}
	_, _ = s.pool.Exec(ctx, `delete from identity.login_lock where email = $1`, email)
	return userID, name, nil
}

// ChangePassword sets a new password for the signed-in user and ends
// their other sessions.
func (s *Service) ChangePassword(ctx context.Context, userID, current, next, keepToken string) error {
	if err := checkPassword(next); err != nil {
		return err
	}
	var hash, salt []byte
	if err := s.pool.QueryRow(ctx, `select password_hash, password_salt from identity.user_account where id = $1`, userID).Scan(&hash, &salt); err != nil {
		return err
	}
	if hash != nil && subtle.ConstantTimeCompare(hash, passwordHash(current, salt)) != 1 {
		return httpx.NewError(http.StatusUnauthorized, "invalid_login", "current password is wrong")
	}
	newSalt, newHash, err := hashPassword(next)
	if err != nil {
		return err
	}
	keep := tokenHash(keepToken)
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update identity.user_account set password_hash = $2, password_salt = $3 where id = $1`, userID, newHash, newSalt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update identity.session set revoked_at = now() where user_id = $1 and revoked_at is null and token_hash <> $2`, userID, keep); err != nil {
			return err
		}
		if s.onAccess != nil {
			return s.onAccess(ctx, tx, contracts.AccessChanged{UserID: userID})
		}
		return nil
	})
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
