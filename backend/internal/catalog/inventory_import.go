package catalog

import (
	"net/http"
	"sort"
	"strings"

	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
)

// Temporary ingredient keys let a recipe reference a new ingredient in the same workbook.
type inventoryImport struct {
	Outlet      string                   `json:"outlet_id"`
	Ingredients map[string]newIngredient `json:"ingredients"`
	Stock       map[string]adjustment    `json:"stock"`
	Recipes     map[string]recipe        `json:"recipes"`
}

func (s *Service) importInventory(c echo.Context) error {
	ctx := c.Request().Context()
	outlet := c.Param("outlet")
	sc, err := s.inventoryScope(ctx, outlet)
	if err != nil {
		return err
	}
	var in inventoryImport
	c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, 4<<20)
	if c.Bind(&in) != nil || in.Outlet != outlet {
		return httpx.BadRequest("Periksa file dan outlet tujuan.")
	}
	n := len(in.Stock) + len(in.Ingredients) + len(in.Recipes)
	if n == 0 || n > 5000 {
		return httpx.BadRequest("Impor harus berisi 1–5.000 perubahan.")
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		resolve := map[string]string{}
		for ref, v := range in.Ingredients {
			if !strings.HasPrefix(ref, "new:") {
				return httpx.BadRequest("Referensi bahan tidak valid.")
			}
			id := ids.New("ing")
			if err := ingredientTx(ctx, tx, sc, outlet, id, v); err != nil {
				return err
			}
			resolve[ref] = id
		}
		lookup := func(id string) string {
			if v, ok := resolve[id]; ok {
				return v
			}
			return id
		}
		// Lock product owners before any stock rows, as in the order workflow.
		products := map[string]int64{}
		for id := range in.Stock {
			if !ids.HasPrefix(id, "ing") {
				products[id] = 0
			}
		}
		for id := range in.Recipes {
			products[id] = 0
		}
		for _, id := range sortedIDs(products) {
			if _, err := lockOwner(ctx, tx, id, sc.BusinessID, outlet); err != nil {
				if db.IsNoRows(err) {
					return httpx.ErrNotFound
				}
				return err
			}
		}
		keys := make([]string, 0, len(in.Stock))
		for id := range in.Stock {
			keys = append(keys, id)
		}
		sort.Strings(keys)
		for _, id := range keys {
			v := in.Stock[id]
			if v.Kind != "count" && v.Kind != "opening" {
				return httpx.BadRequest("Gunakan opname atau stok awal.")
			}
			v.Note = "Impor Excel"
			if _, err := adjustTx(ctx, tx, sc, outlet, id, v); err != nil {
				return err
			}
		}
		for id, r := range in.Recipes {
			if len(r.Parts) == 0 {
				return httpx.BadRequest("Resep kosong tidak dapat diimpor.")
			}
			parts := map[string]int64{}
			for ref, q := range r.Parts {
				parts[lookup(ref)] = q
			}
			r.Parts = parts
			r.Source = lookup(r.Source)
			if err := recipeTx(ctx, tx, sc, outlet, id, &r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return stockError(err)
	}
	return c.JSON(http.StatusOK, map[string]int{"applied": n})
}
