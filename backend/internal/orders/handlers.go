package orders

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// RegisterDevice adds read routes (any device of the outlet).
func (s *Service) RegisterDevice(g *echo.Group) {
	g.GET("/orders", func(c echo.Context) error {
		os, err := s.ListToday(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"orders": os})
	})
	g.GET("/orders/:id", func(c echo.Context) error {
		o, err := s.Get(c.Request().Context(), c.Param("id"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, o)
	})
}

// RegisterCashier adds checkout routes (signed-in cashier).
func (s *Service) RegisterCashier(g *echo.Group) {
	g.POST("/orders", func(c echo.Context) error {
		var in NewOrder
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		o, err := s.Create(c.Request().Context(), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, o)
	})
	g.POST("/orders/:id/pay/qris", func(c echo.Context) error {
		var in struct {
			ClientRequestID string `json:"client_request_id"`
		}
		_ = c.Bind(&in)
		q, err := s.PayQRIS(c.Request().Context(), c.Param("id"), in.ClientRequestID)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, q)
	})
	g.POST("/orders/:id/pay/cash", func(c echo.Context) error {
		var in struct {
			Tendered        int64  `json:"tendered"`
			ClientRequestID string `json:"client_request_id"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		o, err := s.PayCash(c.Request().Context(), c.Param("id"), in.Tendered, in.ClientRequestID)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, o)
	})
	g.POST("/orders/:id/cancel", func(c echo.Context) error {
		o, err := s.Cancel(c.Request().Context(), c.Param("id"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, o)
	})
}
