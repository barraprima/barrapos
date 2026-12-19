package tenant

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// RegisterOps adds internal ops routes. They sit behind ops auth.
func (s *Service) RegisterOps(g *echo.Group) {
	g.PUT("/outlets/:outlet_id/plan", func(c echo.Context) error {
		var in struct {
			Plan string `json:"plan"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.SetPlan(c.Request().Context(), c.Param("outlet_id"), in.Plan); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.POST("/businesses", func(c echo.Context) error {
		var in NewBusiness
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		b, err := s.CreateBusiness(c.Request().Context(), in, "")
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

// RegisterPortal adds session routes that are not scoped to a business.
func (s *Service) RegisterPortal(g *echo.Group) {
	g.POST("/businesses", func(c echo.Context) error {
		u, ok := access.UserFrom(c.Request().Context())
		if !ok {
			return httpx.ErrUnauthorized
		}
		var in NewBusiness
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		b, err := s.CreateBusiness(c.Request().Context(), in, u.ID)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, b)
	})
}

// RegisterBusiness adds routes under /businesses/:business_id (scoped).
func (s *Service) RegisterBusiness(g *echo.Group) {
	g.GET("", func(c echo.Context) error {
		sc, err := access.MustScope(c.Request().Context())
		if err != nil {
			return err
		}
		b, err := s.GetBusiness(c.Request().Context(), sc.BusinessID)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"business": b, "role": sc.Role})
	})
	g.GET("/outlets", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.MustScope(ctx)
		if err != nil {
			return err
		}
		os, err := s.ListOutlets(ctx, sc.BusinessID, sc.OutletFilter())
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"outlets": os})
	})
	g.POST("/outlets", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.RequireAdmin(ctx)
		if err != nil {
			return err
		}
		var in NewOutlet
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		o, err := s.CreateOutlet(ctx, sc.BusinessID, in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, o)
	})
	g.PATCH("/outlets/:outlet_id", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.RequireOutlet(ctx, c.Param("outlet_id"))
		if err != nil {
			return err
		}
		var in OutletUpdate
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		// Managers may edit receipt details of their outlet; the name and
		// business day are owner/admin decisions.
		if !sc.IsAdmin() && (in.Name != nil || in.BusinessDayCutoff != nil) {
			return access.ErrForbidden
		}
		o, err := s.UpdateOutlet(ctx, sc.BusinessID, c.Param("outlet_id"), in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, o)
	})
	g.POST("/outlets/:outlet_id/pro-trial", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.RequireAdmin(ctx)
		if err != nil {
			return err
		}
		o, err := s.StartProTrial(ctx, sc.BusinessID, c.Param("outlet_id"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, o)
	})
	g.PUT("/outlets/:outlet_id/group", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.RequireAdmin(ctx)
		if err != nil {
			return err
		}
		var in struct {
			GroupID string `json:"group_id"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.SetOutletGroup(ctx, sc.BusinessID, c.Param("outlet_id"), in.GroupID); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.GET("/groups", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.MustScope(ctx)
		if err != nil {
			return err
		}
		gs, err := s.ListGroups(ctx, sc.BusinessID)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"groups": gs})
	})
	g.POST("/groups", func(c echo.Context) error {
		ctx := c.Request().Context()
		sc, err := access.RequireAdmin(ctx)
		if err != nil {
			return err
		}
		var in struct {
			Name string `json:"name"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		gr, err := s.CreateGroup(ctx, sc.BusinessID, in.Name)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, gr)
	})
}
