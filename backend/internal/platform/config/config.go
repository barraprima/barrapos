// Package config reads settings from BARRAPOS_* environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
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
}

func Load() (Config, error) {
	c := Config{
		Env:           env("BARRAPOS_ENV", "dev"),
		DatabaseURL:   os.Getenv("BARRAPOS_DATABASE_URL"),
		HTTPAddr:      os.Getenv("BARRAPOS_HTTP_ADDR"),
		LogLevel:      env("BARRAPOS_LOG_LEVEL", "info"),
		LogPretty:     envBool("BARRAPOS_LOG_PRETTY", false),
		JWTSecret:     os.Getenv("BARRAPOS_JWT_SECRET"),
		AccessTTL:     envDuration("BARRAPOS_ACCESS_TTL", 15*time.Minute),
		AdminToken:    os.Getenv("BARRAPOS_ADMIN_TOKEN"),
		SandboxSecret: os.Getenv("BARRAPOS_SANDBOX_SECRET"),
		AckTimeout:    envDuration("BARRAPOS_ACK_TIMEOUT", 10*time.Second),
		MaxResends:    envInt("BARRAPOS_MAX_RESENDS", 3),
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
