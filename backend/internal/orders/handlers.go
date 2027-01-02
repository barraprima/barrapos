package orders

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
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
	g.GET("/tables", func(c echo.Context) error {
		ts, err := s.Tables(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"tables": ts})
	})
	g.GET("/kitchen/tickets", func(c echo.Context) error {
		ts, err := s.KitchenTickets(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"tickets": ts})
	})
	g.POST("/kitchen/tickets/:order_id/:batch/status", func(c echo.Context) error {
		batch, err := strconv.Atoi(c.Param("batch"))
		if err != nil {
			return httpx.BadRequest("batch must be a number")
		}
		var in struct {
			Status string `json:"status"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		t, err := s.SetTicketStatus(c.Request().Context(), c.Param("order_id"), batch, in.Status)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, t)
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
	s.registerInbox(g)
	g.POST("/orders", func(c echo.Context) error {
		var in NewOrder
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		o, err := s.Create(c.Request().Context(), in)
		var busy *TableBusy
		if errors.As(err, &busy) {
			return c.JSON(http.StatusConflict, map[string]any{"error": busy, "request_id": requestid.From(c.Request().Context())})
		}
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, o)
	})
	g.POST("/orders/:id/lines", func(c echo.Context) error {
		var in AddLines
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		o, err := s.AddLines(c.Request().Context(), c.Param("id"), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, o)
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

// RegisterBusiness adds portal routes: an outlet's tables.
func (s *Service) RegisterBusiness(g *echo.Group) {
	g.GET("/outlets/:outlet_id/tables", func(c echo.Context) error {
		ts, err := s.OutletTables(c.Request().Context(), c.Param("outlet_id"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"tables": ts})
	})
	g.PUT("/outlets/:outlet_id/tables", func(c echo.Context) error {
		var in struct {
			Labels []string `json:"labels"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		ts, err := s.SetOutletTables(c.Request().Context(), c.Param("outlet_id"), in.Labels)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"tables": ts})
	})
}
