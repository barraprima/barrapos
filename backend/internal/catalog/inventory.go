package catalog

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v4"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

type stock struct {
	SKU      string `json:"sku,omitempty"`
	Quantity int64  `json:"quantity"`
	Minimum  int64  `json:"minimum"`
	Revision int64  `json:"revision"`
}
type adjustment struct {
	SKU      *string `json:"sku"`
	Kind     string  `json:"kind"`
	Quantity *int64  `json:"quantity"`
	Minimum  *int64  `json:"minimum"`
	Revision int64   `json:"revision"`
	Note     string  `json:"note"`
}
type movement struct {
	Revision  int64     `json:"revision"`
	Kind      string    `json:"kind"`
	Delta     int64     `json:"delta"`
	Balance   int64     `json:"balance"`
	Minimum   int64     `json:"minimum"`
	ActorID   string    `json:"actor_id"`
	Note      string    `json:"note"`
	OrderID   string    `json:"order_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Service) inventoryScope(ctx context.Context, outlet string) (access.Scope, error) {
	sc, err := access.RequireOutlet(ctx, outlet)
	if err != nil {
		return sc, err
	}
	if d, ok := access.DeviceFrom(ctx); ok && d.OutletID != outlet {
		return sc, access.ErrForbidden
	}
	biz, err := s.outlets.OutletBusiness(ctx, outlet)
	if err != nil {
		return sc, err
	}
	if biz != sc.BusinessID {
		return sc, access.ErrForbidden
	}
	return sc, nil
}

func (s *Service) registerInventory(g *echo.Group) {
	g.GET("/inventory/:outlet", s.inventory)
	g.POST("/inventory/:outlet/import", s.importInventory)
	g.POST("/inventory/:outlet/ingredients", s.createIngredient)
	g.POST("/inventory/:outlet/:item/recipe", s.saveRecipe)
	g.POST("/inventory/:outlet/:item", func(c echo.Context) error {
		ctx := c.Request().Context()
		outlet, item := c.Param("outlet"), c.Param("item")
		sc, err := s.inventoryScope(ctx, outlet)
		if err != nil {
			return err
		}
		var in adjustment
		if err = c.Bind(&in); err != nil {
			return httpx.BadRequest("invalid adjustment")
		}
		result, err := s.adjust(ctx, sc, outlet, item, in)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, result)
	})
	g.GET("/inventory/:outlet/:item", func(c echo.Context) error {
		ctx := c.Request().Context()
		outlet := c.Param("outlet")
		_, err := s.inventoryScope(ctx, outlet)
		if err != nil {
			return err
		}
		rows, err := s.pool.Query(ctx, `select m.revision,m.kind,m.delta,m.balance,m.minimum,m.actor_id,m.note,coalesce(m.order_id,''),m.created_at
 from catalog.stock_movement m
 where m.outlet_id=$1 and m.item_id=$2
 order by m.revision desc limit 50`, outlet, c.Param("item"))
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[movement])
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]any{"movements": list})
	})
}

var staleStock = httpx.NewError(http.StatusConflict, "stock_changed", "Stok berubah. Muat ulang sebelum menyimpan.")
var shortStock = httpx.NewError(http.StatusConflict, "insufficient_stock", "Stok tidak mencukupi.")

func (s *Service) adjust(ctx context.Context, sc access.Scope, outlet, item string, in adjustment) (stock, error) {
	var result stock
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		result, err = adjustTx(ctx, tx, sc, outlet, item, in)
		return err
	})
	return result, stockError(err)
}

func stockError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.ConstraintName == "stock_sku" {
		return httpx.NewError(409, "duplicate_sku", "SKU sudah digunakan di outlet ini.")
	}
	return err
}

func adjustTx(ctx context.Context, tx pgx.Tx, sc access.Scope, outlet, item string, in adjustment) (stock, error) {
	var result stock
	in.Note = strings.TrimSpace(in.Note)
	if in.Quantity == nil || *in.Quantity < 0 || *in.Quantity > 1_000_000_000 || len(in.Note) > 500 ||
		(in.Minimum != nil && (*in.Minimum < 0 || *in.Minimum > 1_000_000_000)) {
		return result, httpx.BadRequest("Jumlah atau catatan tidak valid.")
	}

	// Serialize first activation against order lines for previously untracked items.
	var id string
	var err error
	if ids.HasPrefix(item, "ing") {
		err = tx.QueryRow(ctx, `select id from catalog.ingredient where outlet_id=$1 and id=$2`, outlet, item).Scan(&id)
	} else {
		id, err = lockOwner(ctx, tx, item, sc.BusinessID, outlet)
	}
	if db.IsNoRows(err) {
		return result, httpx.ErrNotFound
	}
	if err != nil {
		return result, err
	}
	current, err := lockStock(ctx, tx, outlet, item)
	if err != nil {
		return result, err
	}
	if current.Revision != in.Revision || (in.Kind == "opening") != (current.Revision == 0) {
		return result, staleStock
	}
	delta := *in.Quantity
	switch in.Kind {
	case "opening", "count":
		delta -= current.Quantity
	case "in", "out":
		if delta == 0 {
			return result, httpx.BadRequest("Jumlah harus positif.")
		}
		if in.Kind == "out" {
			delta = -delta
		}
	default:
		return result, httpx.BadRequest("Jenis perubahan tidak valid.")
	}
	if (in.Kind == "out" || in.Kind == "count") && in.Note == "" {
		return result, httpx.BadRequest("Isi alasan perubahan stok.")
	}
	if in.Minimum != nil {
		current.Minimum = *in.Minimum
	}
	if in.SKU != nil {
		current.SKU = strings.TrimSpace(*in.SKU)
		if len(current.SKU) > 64 {
			return result, httpx.BadRequest("SKU maksimal 64 karakter.")
		}
	}
	result, err = recordStock(ctx, tx, outlet, item, current, delta, in.Kind, sc.UserID, in.Note, "")
	return result, err
}

func lockStock(ctx context.Context, tx pgx.Tx, outlet, item string) (stock, error) {
	var v stock
	err := tx.QueryRow(ctx, `select quantity,minimum,revision,sku from catalog.stock where outlet_id=$1 and item_id=$2 for update`, outlet, item).Scan(&v.Quantity, &v.Minimum, &v.Revision, &v.SKU)
	if db.IsNoRows(err) {
		return v, nil
	}
	return v, err
}

func recordStock(ctx context.Context, tx pgx.Tx, outlet, item string, v stock, delta int64, kind, actor, note, order string) (stock, error) {
	v.Quantity += delta
	if v.Quantity < 0 {
		return v, shortStock
	}
	v.Revision++
	_, err := tx.Exec(ctx, `insert into catalog.stock(outlet_id,item_id,quantity,minimum,revision,sku) values($1,$2,$3,$4,$5,$6)
 on conflict(outlet_id,item_id) do update set quantity=excluded.quantity,minimum=excluded.minimum,revision=excluded.revision,sku=excluded.sku`, outlet, item, v.Quantity, v.Minimum, v.Revision, v.SKU)
	if err != nil {
		return v, err
	}
	_, err = tx.Exec(ctx, `insert into catalog.stock_movement(outlet_id,item_id,revision,kind,delta,balance,minimum,actor_id,note,order_id)
 values($1,$2,$3,$4,$5,$6,$7,$8,$9,nullif($10,''))`, outlet, item, v.Revision, kind, delta, v.Quantity, v.Minimum, actor, note, order)
	return v, err
}

// ApplyOrderStock runs inside the order transaction. A nil line slice
// reverses only recorded deductions, including additions to an open bill.
func (s *Service) ApplyOrderStock(ctx context.Context, tx pgx.Tx, outlet, order, number, actor string, lines []LineRequest) error {
	kind := "order"
	quantities := map[string]int64{}
	notes := map[string]string{}
	if lines == nil {
		kind = "cancel"
		rows, err := tx.Query(ctx, `select item_id,sum(delta)::bigint,string_agg(distinct note, ' / ') from catalog.stock_movement where outlet_id=$1 and order_id=$2 group by item_id`, outlet, order)
		if err != nil {
			return err
		}

		for rows.Next() {
			var item, note string
			var delta int64
			if err := rows.Scan(&item, &delta, &note); err != nil {
				rows.Close()
				return err
			}
			quantities[item] = delta
			notes[item] = note
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if len(lines) > 0 {
		for _, line := range lines {
			quantities[line.ItemID] = 0
		}
		// Lock recipe owners in a stable order before reading parts in a fresh snapshot.
		products := sortedIDs(quantities)
		rows, err := tx.Query(ctx, `select id from catalog.item where id=any($1) and archived_at is null and (outlet_id is null or outlet_id=$2) order by id for share`, products, outlet)
		if err != nil {
			return err
		}
		locked, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(locked) != len(products) {
			return httpx.ErrNotFound
		}
		recipes, err := recipesFor(ctx, tx, outlet, products)
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `select g.item_id,o.id,o.name from catalog.option o join catalog.option_group g on g.id=o.group_id where g.item_id=any($1) order by o.id`, products)
		if err != nil {
			return err
		}
		owners, names := map[string]string{}, map[string]string{}
		for rows.Next() {
			var product, choice, name string
			if err := rows.Scan(&product, &choice, &name); err != nil {
				rows.Close()
				return err
			}
			owners[choice], names[choice] = product, name
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, line := range lines {
			var selected []string
			for _, choice := range line.OptionIDs {
				if owners[choice] != line.ItemID {
					return staleStock
				}
				selected = append(selected, names[choice])
			}
			needed, err := requirements(line.ItemID, line.OptionIDs, recipes)
			if err != nil {
				return err
			}
			for id, n := range needed {
				quantities[id] += int64(line.Qty) * n
				if notes[id] == "" {
					notes[id] = number
				}
				if len(selected) > 0 {
					notes[id] += " · " + strings.Join(selected, ", ")
				}
			}
		}
	}
	if len(quantities) == 0 {
		return nil
	}
	// Lock only tracked rows, in the same order for every sale and reversal.
	rows, err := tx.Query(ctx, `select s.item_id,s.quantity,s.minimum,s.revision,s.sku,coalesce(i.name,p.name,o.name,'Produk')
 from catalog.stock s
 left join catalog.ingredient i on i.outlet_id=s.outlet_id and i.id=s.item_id
 left join catalog.item p on p.id=s.item_id
 left join catalog.option o on o.id=s.item_id
 where s.outlet_id=$1 and s.item_id=any($2) order by s.item_id for update of s`, outlet, sortedIDs(quantities))
	if err != nil {
		return err
	}
	type balance struct {
		ID                          string
		Quantity, Minimum, Revision int64
		SKU                         string
		Name                        string
	}
	tracked, err := pgx.CollectRows(rows, pgx.RowToStructByPos[balance])
	if err != nil {
		return err
	}
	for _, row := range tracked {
		if row.Quantity < quantities[row.ID] {
			return httpx.NewError(http.StatusConflict, "insufficient_stock", "Stok "+row.Name+" tidak mencukupi")
		}
	}
	for _, row := range tracked {
		v := stock{row.SKU, row.Quantity, row.Minimum, row.Revision}
		if _, err := recordStock(ctx, tx, outlet, row.ID, v, -quantities[row.ID], kind, actor, notes[row.ID], order); err != nil {
			return err
		}
	}
	return nil
}

func sortedIDs(q map[string]int64) []string {
	keys := make([]string, 0, len(q))
	for id := range q {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	return keys
}
