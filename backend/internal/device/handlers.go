package device

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// RegisterOps adds internal ops routes (behind ops auth).
func (s *Service) RegisterOps(g *echo.Group) {
	g.POST("/outlets/:outlet_id/pairing-codes", func(c echo.Context) error {
		var in struct {
			Mode string `json:"mode"`
		}
		_ = c.Bind(&in)
		p, err := s.CreatePairing(c.Request().Context(), c.Param("outlet_id"), in.Mode)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, p)
	})
}

// RegisterApp adds the unauthenticated device routes used by the app.
func (s *Service) RegisterApp(g *echo.Group) {
	g.POST("/pair", func(c echo.Context) error {
		var in struct {
			Code string `json:"code"`
			Name string `json:"name"`
		}
		if err := c.Bind(&in); err != nil || in.Code == "" {
			return httpx.BadRequest("code is required")
		}
		p, err := s.Pair(c.Request().Context(), strings.ToUpper(strings.TrimSpace(in.Code)), in.Name)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, p)
	})
	g.POST("/token", func(c echo.Context) error {
		var in struct {
			RefreshToken string `json:"refresh_token"`
		}
		if err := c.Bind(&in); err != nil || in.RefreshToken == "" {
			return httpx.ErrUnauthorized
		}
		t, err := s.Refresh(c.Request().Context(), in.RefreshToken)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, t)
	})
}

// BearerToken extracts "Bearer <token>" from a request.
func BearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if t, ok := strings.CutPrefix(h, "Bearer "); ok {
		return strings.TrimSpace(t)
	}
	return ""
}
