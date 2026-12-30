package catalog

import (
	"context"
	"net/http"
	"strings"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
)

type ingredient struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Unit  string `json:"unit"`
	Stock stock  `json:"stock"`
}
type recipe struct {
	Mode     string           `json:"mode"`
	Source   string           `json:"source,omitempty"`
	Revision int64            `json:"revision"`
	Parts    map[string]int64 `json:"parts"`
}

func (s *Service) inventory(c echo.Context) error {
	ctx := c.Request().Context()
	outlet := c.Param("outlet")
	sc, err := s.inventoryScope(ctx, outlet)
	if err != nil {
		return err
	}
	menu, err := s.MenuFor(ctx, sc.BusinessID, outlet, true)
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(ctx, `select i.id,i.name,i.unit,s.quantity,s.minimum,s.revision
 from catalog.ingredient i join catalog.stock s on s.outlet_id=i.outlet_id and s.item_id=i.id
 where i.outlet_id=$1 order by i.name`, outlet)
	if err != nil {
		return err
	}
	ingredients, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ingredient, error) {
		var v ingredient
		err := r.Scan(&v.ID, &v.Name, &v.Unit, &v.Stock.Quantity, &v.Stock.Minimum, &v.Stock.Revision)
		return v, err
	})
	if err != nil {
		return err
	}
	recipes, err := recipesFor(ctx, s.pool, outlet, nil)
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]any{"items": menu.Items, "ingredients": ingredients, "recipes": recipes})
}

func (s *Service) createIngredient(c echo.Context) error {
	ctx := c.Request().Context()
	outlet := c.Param("outlet")
	sc, err := s.inventoryScope(ctx, outlet)
	if err != nil {
		return err
	}
	var in newIngredient
	if c.Bind(&in) != nil {
		return httpx.BadRequest("Data bahan tidak valid.")
	}
	id := ids.New("ing")
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return ingredientTx(ctx, tx, sc, outlet, id, in) })
	if err != nil {
		return err
	}
	return c.JSON(201, map[string]string{"id": id})
}

type newIngredient struct {
	Name     string `json:"name"`
	Unit     string `json:"unit"`
	Quantity int64  `json:"quantity"`
	Minimum  int64  `json:"minimum"`
}

func ingredientTx(ctx context.Context, tx pgx.Tx, sc access.Scope, outlet, id string, in newIngredient) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 120 || (in.Unit != "g" && in.Unit != "ml" && in.Unit != "pcs") || in.Quantity < 0 || in.Quantity > 1e9 || in.Minimum < 0 || in.Minimum > 1e9 {
		return httpx.BadRequest("Periksa nama, satuan, dan jumlah bahan.")
	}

	if _, err := recordStock(ctx, tx, outlet, id, stock{Minimum: in.Minimum}, in.Quantity, "opening", sc.UserID, "", ""); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `insert into catalog.ingredient(outlet_id,id,name,unit) values($1,$2,$3,$4) on conflict do nothing`, outlet, id, in.Name, in.Unit)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.NewError(http.StatusConflict, "duplicate_ingredient", "Nama bahan sudah digunakan.")
	}
	return nil
}

func (s *Service) saveRecipe(c echo.Context) error {
	ctx := c.Request().Context()
	outlet, item := c.Param("outlet"), c.Param("item")
	sc, err := s.inventoryScope(ctx, outlet)
	if err != nil {
		return err
	}
	var in recipe
	if c.Bind(&in) != nil {
		return httpx.BadRequest("Resep tidak valid.")
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return recipeTx(ctx, tx, sc, outlet, item, &in) })
	if err != nil {
		return err
	}
	in.Revision++
	return c.JSON(200, in)
}

func recipeTx(ctx context.Context, tx pgx.Tx, sc access.Scope, outlet, item string, in *recipe) error {
	if in.Parts == nil || len(in.Parts) > 100 {
		return httpx.BadRequest("Resep tidak valid.")
	}

	id, err := lockOwner(ctx, tx, item, sc.BusinessID, outlet)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if in.Mode == "" || len(in.Parts) == 0 {
		in.Mode = "replace"
		in.Source = ""
	}
	if id == item && in.Mode != "replace" {
		return httpx.BadRequest("Resep produk tidak valid.")
	}
	switch in.Mode {
	case "swap":
		var valid bool
		err = tx.QueryRow(ctx, `select exists(select 1 from catalog.ingredient where outlet_id=$1 and id=$2)`, outlet, in.Source).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid || len(in.Parts) != 1 || in.Parts[in.Source] != 0 {
			return httpx.BadRequest("Pilih satu bahan asal dan satu pengganti berbeda.")
		}
	case "add", "replace":
		in.Source = ""
	default:
		return httpx.BadRequest("Jenis resep tidak valid.")
	}
	var revision int64
	err = tx.QueryRow(ctx, `select revision from catalog.recipe where outlet_id=$1 and item_id=$2`, outlet, item).Scan(&revision)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	if in.Revision != revision {
		return staleStock
	}
	_, err = tx.Exec(ctx, `insert into catalog.recipe(outlet_id,item_id,revision,product_id,mode,source_id) values($1,$2,$3,$4,$5,nullif($6,'')) on conflict(outlet_id,item_id) do update set revision=excluded.revision,mode=excluded.mode,source_id=excluded.source_id`, outlet, item, revision+1, id, in.Mode, in.Source)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `delete from catalog.recipe_part where outlet_id=$1 and item_id=$2`, outlet, item); err != nil {
		return err
	}
	for ingredient, q := range in.Parts {
		if q < 1 || q > 1e9 {
			return httpx.BadRequest("Jumlah bahan tidak valid.")
		}
		tag, err := tx.Exec(ctx, `insert into catalog.recipe_part(outlet_id,item_id,ingredient_id,quantity)
 select outlet_id,$2,id,$4 from catalog.ingredient where outlet_id=$1 and id=$3`, outlet, item, ingredient, q)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpx.BadRequest("Bahan tidak ditemukan di outlet ini.")
		}
	}
	return nil
}
