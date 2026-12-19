// Package config reads settings from BARRAPOS_* environment variables.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env           string // dev, staging, prod
	DatabaseURL   string
	HTTPAddr      string // overrides the role's default listen address
	LogLevel      string
	LogPretty     bool
	JWTSecret     string
	AccessTTL     time.Duration
	AdminToken    string // temporary ops auth until the identity module exists
	SandboxSecret string // HMAC secret of the sandbox payment provider
	AckTimeout    time.Duration
	MaxResends    int
	CookieDomain  string   // e.g. .barrapos.id; empty = host only
	CORSOrigins   []string // portal origins allowed to call the API with cookies
	OTPSender     string   // "log" (dev) until an SMS provider is chosen
	IntentTTL     time.Duration
	// SecretsKey encrypts merchants' aggregator keys (32 bytes, base64).
	SecretsKey []byte
	// HookBaseURL is the public ingress URL shown to owners as the
	// Midtrans notification URL, e.g. https://hooks.barrapos.id.
	HookBaseURL      string
	MidtransBaseURL  string // test override of the Midtrans API host
	MidtransAcquirer string // dynamic QRIS acquirer: gopay or "airpay shopee"
}

func Load() (Config, error) {
	c := Config{
		Env:              env("BARRAPOS_ENV", "dev"),
		DatabaseURL:      os.Getenv("BARRAPOS_DATABASE_URL"),
		HTTPAddr:         os.Getenv("BARRAPOS_HTTP_ADDR"),
		LogLevel:         env("BARRAPOS_LOG_LEVEL", "info"),
		LogPretty:        envBool("BARRAPOS_LOG_PRETTY", false),
		JWTSecret:        os.Getenv("BARRAPOS_JWT_SECRET"),
		AccessTTL:        envDuration("BARRAPOS_ACCESS_TTL", 15*time.Minute),
		AdminToken:       os.Getenv("BARRAPOS_ADMIN_TOKEN"),
		SandboxSecret:    os.Getenv("BARRAPOS_SANDBOX_SECRET"),
		AckTimeout:       envDuration("BARRAPOS_ACK_TIMEOUT", 10*time.Second),
		MaxResends:       envInt("BARRAPOS_MAX_RESENDS", 3),
		CookieDomain:     os.Getenv("BARRAPOS_COOKIE_DOMAIN"),
		CORSOrigins:      splitList(os.Getenv("BARRAPOS_CORS_ORIGINS")),
		OTPSender:        env("BARRAPOS_OTP_SENDER", "log"),
		IntentTTL:        envDuration("BARRAPOS_INTENT_TTL", 5*time.Minute),
		HookBaseURL:      os.Getenv("BARRAPOS_HOOK_BASE_URL"),
		MidtransBaseURL:  os.Getenv("BARRAPOS_MIDTRANS_BASE_URL"),
		MidtransAcquirer: env("BARRAPOS_MIDTRANS_ACQUIRER", "gopay"),
	}
	if k := os.Getenv("BARRAPOS_SECRETS_KEY"); k != "" {
		b, err := base64.StdEncoding.DecodeString(k)
		if err != nil || len(b) != 32 {
			return c, fmt.Errorf("BARRAPOS_SECRETS_KEY must be 32 bytes, base64 encoded")
		}
		c.SecretsKey = b
	} else if c.Env != "dev" {
		return c, fmt.Errorf("BARRAPOS_SECRETS_KEY is required outside dev")
	}
	if c.OTPSender == "log" && c.Env == "prod" {
		return c, fmt.Errorf("BARRAPOS_OTP_SENDER=log is not allowed in prod")
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("BARRAPOS_DATABASE_URL is required")
	}
	if c.Env != "dev" && len(c.JWTSecret) < 32 {
		return c, fmt.Errorf("BARRAPOS_JWT_SECRET must be at least 32 characters outside dev")
	}
	if c.JWTSecret == "" {
		c.JWTSecret = "dev-only-insecure-secret-change-me-0000"
	}
	return c, nil
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envBool(k string, def bool) bool {
	if v, err := strconv.ParseBool(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func envDuration(k string, def time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(k)); err == nil {
		return v
	}
	return def
}
