// Package logx sets up structured JSON logging. Every log line written
// through a request or job context carries service and request_id.
package logx

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/rs/zerolog"

	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

var base = zerolog.New(os.Stdout).With().Timestamp().Logger()

// Init configures the process logger.
func Init(service, level string, pretty bool) {
	var w io.Writer = os.Stdout
	if pretty {
		w = zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.RFC3339}
	}
	lvl, err := zerolog.ParseLevel(level)
	if err != nil || level == "" {
		lvl = zerolog.InfoLevel
	}
	zerolog.TimeFieldFormat = time.RFC3339Nano
	base = zerolog.New(w).Level(lvl).With().Timestamp().Str("service", service).Logger()
}

// Base returns the process logger, without request fields.
func Base() *zerolog.Logger { return &base }

// WithRequest returns ctx with a logger that includes request_id.
func WithRequest(ctx context.Context) context.Context {
	l := base.With().Str("request_id", requestid.From(ctx)).Logger()
	return l.WithContext(ctx)
}

// Ctx returns the logger stored in ctx, or the base logger.
func Ctx(ctx context.Context) *zerolog.Logger {
	l := zerolog.Ctx(ctx)
	if l.GetLevel() == zerolog.Disabled {
		return &base
	}
	return l
}

// With adds fields to the logger in ctx.
func With(ctx context.Context, fields map[string]string) context.Context {
	lc := Ctx(ctx).With()
	for k, v := range fields {
		if v != "" {
			lc = lc.Str(k, v)
		}
	}
	l := lc.Logger()
	return l.WithContext(ctx)
}
