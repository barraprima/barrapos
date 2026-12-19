package ledger

import (
	"net/http"
	"strconv"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/bizday"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// RegisterDevice adds app routes that need only a device token.
func (s *Service) RegisterDevice(g *echo.Group) {
	g.GET("/feed", func(c echo.Context) error {
		since := time.Now().Add(-24 * time.Hour)
		if v := c.QueryParam("since"); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				return httpx.BadRequest("since must be RFC 3339")
			}
			since = t
		}
		es, err := s.ShiftFeed(c.Request().Context(), since)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"entries": es})
	})
}

// RegisterCashier adds app routes that need a signed-in cashier.
func (s *Service) RegisterCashier(g *echo.Group) {
	g.POST("/petty-cash", func(c echo.Context) error {
		var in NewCashMove
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		m, err := s.RecordCashMove(c.Request().Context(), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, m)
	})
	g.GET("/petty-cash", func(c echo.Context) error {
		ms, err := s.PettyInCurrentShift(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"items": ms})
	})
	g.GET("/summary/today", func(c echo.Context) error {
		d, err := s.OutletToday(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, d)
	})
	g.POST("/cash-sales", func(c echo.Context) error {
		var in CashSale
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		e, err := s.RecordCashSale(c.Request().Context(), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, e)
	})
}

// RegisterBusiness adds portal routes: transactions and daily summary.
// Dates are business days (YYYY-MM-DD); the default is the last 7 days.
func (s *Service) RegisterBusiness(g *echo.Group) {
	g.GET("/petty-cash", func(c echo.Context) error {
		from, to, err := dayRange(c)
		if err != nil {
			return err
		}
		ms, err := s.PettyCash(c.Request().Context(), c.QueryParam("outlet_id"), from, to)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"items": ms})
	})
	g.GET("/transactions", func(c echo.Context) error {
		from, to, err := dayRange(c)
		if err != nil {
			return err
		}
		limit, _ := strconv.Atoi(c.QueryParam("limit"))
		es, err := s.List(c.Request().Context(), ListFilter{
			OutletID: c.QueryParam("outlet_id"), From: from, To: to, Method: c.QueryParam("method"), Limit: limit,
		})
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"transactions": es})
	})
	g.GET("/summary", func(c echo.Context) error {
		from, to, err := dayRange(c)
		if err != nil {
			return err
		}
		rows, err := s.Summary(c.Request().Context(), c.QueryParam("outlet_id"), from, to)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"from": from.Format(time.DateOnly), "to": to.Format(time.DateOnly), "rows": rows})
	})
}

func dayRange(c echo.Context) (time.Time, time.Time, error) {
	today, _ := bizday.Today(time.Now(), "Asia/Jakarta", "00:00")
	from, to := today.AddDate(0, 0, -6), today
	if v := c.QueryParam("from"); v != "" {
		t, err := time.Parse(time.DateOnly, v)
		if err != nil {
			return from, to, httpx.BadRequest("from must be YYYY-MM-DD")
		}
		from = t
	}
	if v := c.QueryParam("to"); v != "" {
		t, err := time.Parse(time.DateOnly, v)
		if err != nil {
			return from, to, httpx.BadRequest("to must be YYYY-MM-DD")
		}
		to = t
	}
	if to.Before(from) || to.Sub(from) > 366*24*time.Hour {
		return from, to, httpx.BadRequest("date range must be 1 to 366 days")
	}
	return from, to, nil
}
