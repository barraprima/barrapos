// Package requestid carries the X-Request-Id of an operation through
// HTTP handlers, background jobs, WebSocket deliveries and outbound calls.
package requestid

import (
	"context"

	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// Header is the HTTP header used to receive and return the request ID.
const Header = "X-Request-Id"

const maxLen = 128

type ctxKey struct{}

// New returns a fresh request ID.
func New() string { return ids.New("req") }

// With returns a copy of ctx that carries id.
func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// From returns the request ID in ctx, or "" when there is none.
func From(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// Valid reports whether an incoming request ID is safe to reuse and log.
// Only letters, digits and - _ . : are accepted, up to 128 characters.
func Valid(id string) bool {
	if id == "" || len(id) > maxLen {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.', r == ':':
		default:
			return false
		}
	}
	return true
}

// Ensure returns ctx with a request ID, keeping an existing one.
func Ensure(ctx context.Context) (context.Context, string) {
	if id := From(ctx); id != "" {
		return ctx, id
	}
	id := New()
	return With(ctx, id), id
}
