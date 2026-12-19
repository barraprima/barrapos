package staff

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/requestid"
)

// StaffTokenHeader carries the cashier session on app requests.
const StaffTokenHeader = "X-Staff-Token"

// CashierMiddleware requires a signed-in cashier on the device.
func (s *Service) CashierMiddleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		ctx := c.Request().Context()
		cashier, err := s.Authenticate(ctx, c.Request().Header.Get(StaffTokenHeader))
		if err != nil {
			return err
		}
		c.SetRequest(c.Request().WithContext(access.WithCashier(ctx, cashier)))
		return next(c)
	}
}

// RegisterDevice adds app routes that need only a device token.
func (s *Service) RegisterDevice(g *echo.Group) {
	g.GET("/staff", func(c echo.Context) error {
		dev, _ := access.DeviceFrom(c.Request().Context())
		r, err := s.RosterForOutlet(c.Request().Context(), dev.OutletID)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"staff": r})
	})
	g.POST("/staff/sign-in", func(c echo.Context) error {
		var in struct {
			MemberID string `json:"member_id"`
			PIN      string `json:"pin"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		out, err := s.SignIn(c.Request().Context(), in.MemberID, in.PIN)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, out)
	})
	g.GET("/shifts/current", func(c echo.Context) error {
		sh, err := s.CurrentShift(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, sh)
	})
}

// RegisterCashier adds app routes that need a signed-in cashier.
func (s *Service) RegisterCashier(g *echo.Group) {
	g.POST("/staff/sign-out", func(c echo.Context) error {
		if err := s.SignOut(c.Request().Context()); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.POST("/shifts/open", func(c echo.Context) error {
		var in struct {
			OpeningCash int64 `json:"opening_cash"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		sh, err := s.OpenShift(c.Request().Context(), in.OpeningCash)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, sh)
	})
	g.POST("/shifts/close", func(c echo.Context) error {
		var in struct {
			CountedCash int64  `json:"counted_cash"`
			Reason      string `json:"variance_reason"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		sh, err := s.CloseShift(c.Request().Context(), in.CountedCash, in.Reason)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, sh)
	})
}

// RegisterBusiness adds portal routes.
func (s *Service) RegisterBusiness(g *echo.Group) {
	g.GET("/staff", func(c echo.Context) error {
		ms, err := s.ListMembers(c.Request().Context())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"staff": ms})
	})
	g.POST("/staff", func(c echo.Context) error {
		var in NewMember
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		m, err := s.CreateMember(c.Request().Context(), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, m)
	})
	g.PATCH("/staff/:id", func(c echo.Context) error {
		var in MemberUpdate
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.UpdateMember(c.Request().Context(), c.Param("id"), in); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.GET("/shifts", func(c echo.Context) error {
		limit, _ := strconv.Atoi(c.QueryParam("limit"))
		sh, err := s.ListShifts(c.Request().Context(), c.QueryParam("outlet_id"), limit)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"shifts": sh})
	})
}

// RegisterPublic adds the app login (no device token yet).
func (s *Service) RegisterPublic(g *echo.Group) {
	g.POST("/login", func(c echo.Context) error {
		var in LoginRequest
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		r, err := s.Login(c.Request().Context(), in)
		var choose *ChooseOutlet
		if errors.As(err, &choose) {
			return c.JSON(http.StatusConflict, map[string]any{"error": choose, "request_id": requestid.From(c.Request().Context())})
		}
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, r)
	})
}
