package tenant

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// RegisterOps adds internal ops routes. They sit behind ops auth.
func (s *Service) RegisterOps(g *echo.Group) {
	g.POST("/businesses", func(c echo.Context) error {
		var in NewBusiness
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		b, err := s.CreateBusiness(c.Request().Context(), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, b)
	})
	g.POST("/businesses/:business_id/outlets", func(c echo.Context) error {
		var in NewOutlet
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		o, err := s.CreateOutlet(c.Request().Context(), c.Param("business_id"), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, o)
	})
}
