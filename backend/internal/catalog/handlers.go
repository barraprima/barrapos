package catalog

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
)

// RegisterBusiness adds the portal menu editor routes.
func (s *Service) RegisterBusiness(g *echo.Group) {
	s.registerInventory(g)
	g.GET("/menu", func(c echo.Context) error {
		ctx := c.Request().Context()
		outletID := c.QueryParam("outlet_id")
		sc, err := access.RequireOutlet(ctx, outletID)
		if err != nil {
			return err
		}
		m, err := s.MenuFor(ctx, sc.BusinessID, outletID, true)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, m)
	})
	g.POST("/categories", func(c echo.Context) error {
		var in Category
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		cat, err := s.CreateCategory(c.Request().Context(), in.Name, in.Sort)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, cat)
	})
	g.PATCH("/categories/:id", func(c echo.Context) error {
		var in struct {
			Name string `json:"name"`
			Sort *int   `json:"sort"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.UpdateCategory(c.Request().Context(), c.Param("id"), in.Name, in.Sort); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.DELETE("/categories/:id", func(c echo.Context) error {
		if err := s.DeleteCategory(c.Request().Context(), c.Param("id")); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.POST("/items", func(c echo.Context) error {
		var in ItemInput
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		id, err := s.SaveItem(c.Request().Context(), "", in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusCreated, map[string]string{"id": id})
	})
	g.PUT("/items/:id", func(c echo.Context) error {
		var in ItemInput
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if _, err := s.SaveItem(c.Request().Context(), c.Param("id"), in); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.DELETE("/items/:id", func(c echo.Context) error {
		if err := s.ArchiveItem(c.Request().Context(), c.Param("id")); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
	g.PUT("/items/:id/outlets/:outlet_id", func(c echo.Context) error {
		var in OutletOverride
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.SetOutletOverride(c.Request().Context(), c.Param("id"), c.Param("outlet_id"), in); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
}

// RegisterDevice adds the app's menu route (cached by ETag = version).
func (s *Service) RegisterDevice(g *echo.Group) {
	g.GET("/menu", func(c echo.Context) error {
		ctx := c.Request().Context()
		dev, _ := access.DeviceFrom(ctx)
		m, err := s.MenuFor(ctx, dev.BusinessID, dev.OutletID, false)
		if err != nil {
			return err
		}
		// Keep the manager's manual availability separate from stock.
		for i, it := range m.Items {
			if it.Sellable != nil && *it.Sellable == 0 {
				m.Items[i].Available = false
			}
		}
		etag := `"` + m.Version + `"`
		if c.Request().Header.Get("If-None-Match") == etag {
			return c.NoContent(http.StatusNotModified)
		}
		c.Response().Header().Set("ETag", etag)
		return c.JSON(http.StatusOK, m)
	})
}

// RegisterCashier adds routes a signed-in cashier uses.
func (s *Service) RegisterCashier(g *echo.Group) {
	g.PUT("/menu/items/:id/available", func(c echo.Context) error {
		ctx := c.Request().Context()
		dev, _ := access.DeviceFrom(ctx)
		var in struct {
			Available bool `json:"available"`
		}
		if err := c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid JSON body")
		}
		if err := s.SetAvailable(ctx, dev.BusinessID, dev.OutletID, c.Param("id"), in.Available); err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})
}
