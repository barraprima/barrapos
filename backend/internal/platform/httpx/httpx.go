// Package httpx builds the HTTP server shared by every role: request ID,
// access log, panic recovery and one JSON error format.
package httpx

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog"

	"github.com/barraprima/barrapos/backend/internal/platform/logx"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

// Error is a client-facing error with a stable code.
type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func NewError(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

var (
	ErrUnauthorized = NewError(http.StatusUnauthorized, "unauthorized", "missing or invalid credentials")
	ErrNotFound     = NewError(http.StatusNotFound, "not_found", "resource not found")
)

func BadRequest(msg string) *Error { return NewError(http.StatusBadRequest, "bad_request", msg) }

// New returns an Echo server with the shared middleware.
func New() *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.HTTPErrorHandler = errorHandler
	e.Use(RequestID, AccessLog, Recover)
	return e
}

// RequestID reads X-Request-Id, or creates one, and puts it on the
// context, the response and the logger.
func RequestID(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		req := c.Request()
		id := req.Header.Get(requestid.Header)
		if !requestid.Valid(id) {
			id = requestid.New()
		}
		ctx := logx.WithRequest(requestid.With(req.Context(), id))
		c.SetRequest(req.WithContext(ctx))
		c.Response().Header().Set(requestid.Header, id)
		return next(c)
	}
}

// AccessLog writes one line per request.
func AccessLog(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		start := time.Now()
		err := next(c)
		if err != nil {
			c.Error(err)
		}
		status := c.Response().Status
		var ev *zerolog.Event
		l := logx.Ctx(c.Request().Context())
		switch {
		case status >= 500:
			ev = l.Error()
		case status >= 400:
			ev = l.Warn()
		default:
			ev = l.Info()
		}
		ev.Str("method", c.Request().Method).
			Str("path", c.Path()).
			Int("status", status).
			Dur("latency", time.Since(start)).
			Str("remote_ip", c.RealIP()).
			Msg("http request")
		return nil
	}
}

// Recover turns a panic into a 500 and logs it.
func Recover(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) (err error) {
		defer func() {
			if r := recover(); r != nil {
				logx.Ctx(c.Request().Context()).Error().Interface("panic", r).Msg("panic recovered")
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		return next(c)
	}
}

func errorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	var (
		he  *Error
		ee  *echo.HTTPError
		out = &Error{Status: http.StatusInternalServerError, Code: "internal", Message: "internal error"}
	)
	switch {
	case errors.As(err, &he):
		out = he
	case errors.As(err, &ee):
		out = &Error{Status: ee.Code, Code: http.StatusText(ee.Code), Message: fmt.Sprint(ee.Message)}
	default:
		logx.Ctx(c.Request().Context()).Error().Err(err).Msg("unhandled error")
	}
	_ = c.JSON(out.Status, map[string]any{
		"error":      out,
		"request_id": requestid.From(c.Request().Context()),
	})
}

// Transport adds X-Request-Id from the request context to outbound calls,
// for example calls to the payment aggregator.
type Transport struct{ Base http.RoundTripper }

func (t Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	if id := requestid.From(r.Context()); id != "" && r.Header.Get(requestid.Header) == "" {
		r = r.Clone(r.Context())
		r.Header.Set(requestid.Header, id)
	}
	return base.RoundTrip(r)
}
