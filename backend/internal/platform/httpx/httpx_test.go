package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

func TestRequestIDKeepsValidIncomingID(t *testing.T) {
	e := New()
	var seen string
	e.GET("/x", func(c echo.Context) error {
		seen = requestid.From(c.Request().Context())
		return c.NoContent(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(requestid.Header, "abc-123")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if seen != "abc-123" {
		t.Fatalf("context request id = %q, want abc-123", seen)
	}
	if got := rec.Header().Get(requestid.Header); got != "abc-123" {
		t.Fatalf("response header = %q, want abc-123", got)
	}
}

func TestRequestIDReplacesInvalidIncomingID(t *testing.T) {
	e := New()
	e.GET("/x", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(requestid.Header, "bad id\nwith newline")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	got := rec.Header().Get(requestid.Header)
	if !strings.HasPrefix(got, "req_") {
		t.Fatalf("response header = %q, want generated req_ id", got)
	}
}

func TestErrorBodyCarriesRequestID(t *testing.T) {
	e := New()
	e.GET("/x", func(c echo.Context) error { return ErrNotFound })

	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set(requestid.Header, "trace-1")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"request_id":"trace-1"`) {
		t.Fatalf("body missing request_id: %s", rec.Body.String())
	}
}

func TestTransportForwardsRequestID(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get(requestid.Header)
	}))
	defer srv.Close()

	client := &http.Client{Transport: Transport{}}
	req, _ := http.NewRequestWithContext(requestid.With(t.Context(), "out-1"), http.MethodGet, srv.URL, nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got != "out-1" {
		t.Fatalf("outbound header = %q, want out-1", got)
	}
}
