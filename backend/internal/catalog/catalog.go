// Package catalog owns the Pro menu: categories, items, option groups
// (variants and add-ons) and per-outlet price, visibility and stock.
package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// OutletLookup is implemented by the tenant module.
type OutletLookup interface {
	OutletBusiness(ctx context.Context, outletID string) (string, error)
}

type Service struct {
	pool    *pgxpool.Pool
	outlets OutletLookup
}

func NewService(pool *pgxpool.Pool, outlets OutletLookup) *Service {
	return &Service{pool: pool, outlets: outlets}
}

type Category struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Sort int    `json:"sort"`
}

type Option struct {
	Stock      *stock `json:"stock,omitempty"`
	Sellable   *int64 `json:"sellable,omitempty"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	PriceDelta int64  `json:"price_delta"`
}

type OptionGroup struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	MinSelect int      `json:"min_select"`
	MaxSelect int      `json:"max_select"`
	Options   []Option `json:"options"`
}

// Item is an item as seen at one outlet (resolved price and stock). The
// portal also gets BasePrice and the outlet override.
type Item struct {
	ChoiceLimits       map[string]int64 `json:"choice_limits,omitempty"`
	HasChoiceInventory bool             `json:"has_choice_inventory,omitempty"`
	Sellable           *int64           `json:"sellable,omitempty"`
	Stock              *stock           `json:"stock,omitempty"`
	ID                 string           `json:"id"`
	CategoryID         string           `json:"category_id,omitempty"`
	OutletID           string           `json:"outlet_id,omitempty"` // outlet-only item
	Name               string           `json:"name"`
	Description        string           `json:"description,omitempty"`
	BasePrice          int64            `json:"base_price"`
	Price              int64            `json:"price"`
	OutletPrice        *int64           `json:"outlet_price,omitempty"`
	Hidden             bool             `json:"hidden"`
	Available          bool             `json:"available"`
	SoldOutAt          *time.Time       `json:"sold_out_at,omitempty"`
	Sort               int              `json:"sort"`
	OptionGroups       []OptionGroup    `json:"option_groups"`
}

// Menu is an outlet's menu. Version changes whenever anything visible changes.
type Menu struct {
	OutletID   string     `json:"outlet_id"`
	Version    string     `json:"version"`
	Categories []Category `json:"categories"`
	Items      []Item     `json:"items"`
}

// MenuFor resolves the menu of one outlet. withHidden keeps hidden items
// (portal); the app and web menu never see them.
func (s *Service) MenuFor(ctx context.Context, businessID, outletID string, withHidden bool) (Menu, error) {
	m := Menu{OutletID: outletID, Categories: []Category{}, Items: []Item{}}
	rows, err := s.pool.Query(ctx, `select id, name, sort from catalog.category where business_id = $1 order by sort, name`, businessID)
	if err != nil {
		return m, err
	}
	if m.Categories, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Category]); err != nil {
		return m, err
	}
	rows, err = s.pool.Query(ctx, `
		select i.id, coalesce(i.category_id, ''), coalesce(i.outlet_id, ''), i.name, i.description, i.base_price,
		       coalesce(oi.price, i.base_price), oi.price, coalesce(oi.hidden, false), coalesce(oi.available, true), oi.sold_out_at, i.sort, st.quantity,st.minimum,st.revision,coalesce(st.sku,''),
 least(st.quantity,(select min(b.quantity/p.quantity) from catalog.recipe_part p
 join catalog.stock b on b.outlet_id=p.outlet_id and b.item_id=p.ingredient_id
 where p.outlet_id=$2 and p.item_id=i.id))
		from catalog.item i
		left join catalog.outlet_item oi on oi.item_id = i.id and oi.outlet_id = $2
		left join catalog.stock st on st.item_id=i.id and st.outlet_id=$2
		left join catalog.category c on c.id = i.category_id
		where i.business_id = $1 and i.archived_at is null and (i.outlet_id is null or i.outlet_id = $2)
		order by coalesce(c.sort, 2147483647), c.name, i.sort, i.name`, businessID, outletID)
	if err != nil {
		return m, err
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Item, error) {
		var it Item
		var qty, minimum, revision *int64
		var sku string
		err := r.Scan(&it.ID, &it.CategoryID, &it.OutletID, &it.Name, &it.Description, &it.BasePrice,
			&it.Price, &it.OutletPrice, &it.Hidden, &it.Available, &it.SoldOutAt, &it.Sort, &qty, &minimum, &revision, &sku, &it.Sellable)
		if err == nil && qty != nil {
			it.Stock = &stock{sku, *qty, *minimum, *revision}
		}
		it.OptionGroups = []OptionGroup{}
		return it, err
	})
	if err != nil {
		return m, err
	}
	groups, err := s.optionGroups(ctx, businessID)
	if err != nil {
		return m, err
	}
	for _, it := range items {
		if it.Hidden && !withHidden {
			continue
		}
		if g, ok := groups[it.ID]; ok {
			it.OptionGroups = g
		}
		m.Items = append(m.Items, it)
	}
	if err := s.optionAvailability(ctx, outletID, m.Items); err != nil {
		return m, err
	}
	b, _ := json.Marshal(struct {
		C []Category
		I []Item
	}{m.Categories, m.Items})
	sum := sha256.Sum256(b)
	m.Version = hex.EncodeToString(sum[:8])
	return m, nil
}

func (s *Service) optionGroups(ctx context.Context, businessID string) (map[string][]OptionGroup, error) {
	rows, err := s.pool.Query(ctx, `
		select g.item_id, g.id, g.name, g.min_select, g.max_select, o.id, o.name, o.price_delta
		from catalog.option_group g join catalog.item i on i.id = g.item_id
		left join catalog.option o on o.group_id = g.id
		where i.business_id = $1 and i.archived_at is null
		order by g.item_id, g.sort, g.id, o.sort, o.id`, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]OptionGroup{}
	for rows.Next() {
		var itemID, gid, gname string
		var min, max int
		var oid, oname *string
		var delta *int64
		if err := rows.Scan(&itemID, &gid, &gname, &min, &max, &oid, &oname, &delta); err != nil {
			return nil, err
		}
		gs := out[itemID]
		if len(gs) == 0 || gs[len(gs)-1].ID != gid {
			gs = append(gs, OptionGroup{ID: gid, Name: gname, MinSelect: min, MaxSelect: max, Options: []Option{}})
		}
		if oid != nil {
			g := &gs[len(gs)-1]
			g.Options = append(g.Options, Option{ID: *oid, Name: *oname, PriceDelta: *delta})
		}
		out[itemID] = gs
	}
	return out, rows.Err()
}

// --- editing (portal) ---------------------------------------------------

type NewOptionGroup struct {
	Name      string `json:"name"`
	MinSelect int    `json:"min_select"`
	MaxSelect int    `json:"max_select"`
	Options   []struct {
		ID         string `json:"id,omitempty"`
		Name       string `json:"name"`
		PriceDelta int64  `json:"price_delta"`
	} `json:"options"`
}

type ItemInput struct {
	CategoryID   string           `json:"category_id"`
	OutletID     string           `json:"outlet_id"` // only on create: an outlet-only item
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	BasePrice    int64            `json:"base_price"`
	Sort         int              `json:"sort"`
	OptionGroups []NewOptionGroup `json:"option_groups"`
}

func (in *ItemInput) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		return httpx.BadRequest("name is required (max 80 characters)")
	}
	if in.BasePrice < 0 || in.BasePrice > 100_000_000 {
		return httpx.BadRequest("base_price is out of range")
	}
	for _, g := range in.OptionGroups {
		if strings.TrimSpace(g.Name) == "" || len(g.Options) == 0 {
			return httpx.BadRequest("each option group needs a name and options")
		}
		if g.MaxSelect < 1 || g.MinSelect < 0 || g.MinSelect > g.MaxSelect || g.MaxSelect > len(g.Options) {
			return httpx.BadRequest("option group " + g.Name + ": 0 <= min_select <= max_select <= number of options")
		}
	}
	return nil
}

// CreateCategory adds a menu category (owner/admin).
func (s *Service) CreateCategory(ctx context.Context, name string, sort int) (Category, error) {
	sc, err := access.RequireAdmin(ctx)
	if err != nil {
		return Category{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return Category{}, httpx.BadRequest("name is required")
	}
	c := Category{ID: ids.New("cat"), Name: name, Sort: sort}
	_, err = s.pool.Exec(ctx, `insert into catalog.category (id, business_id, name, sort) values ($1, $2, $3, $4)`, c.ID, sc.BusinessID, c.Name, c.Sort)
	return c, err
}

func (s *Service) UpdateCategory(ctx context.Context, id, name string, sort *int) error {
	sc, err := access.RequireAdmin(ctx)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `update catalog.category set name = coalesce(nullif($3, ''), name), sort = coalesce($4, sort)
		where id = $1 and business_id = $2`, id, sc.BusinessID, strings.TrimSpace(name), sort)
	if err == nil && tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return err
}

func (s *Service) DeleteCategory(ctx context.Context, id string) error {
	sc, err := access.RequireAdmin(ctx)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `delete from catalog.category where id = $1 and business_id = $2`, id, sc.BusinessID)
	if err == nil && tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return err
}

// SaveItem creates (id == "") or replaces an item with its option groups.
// Owner/admin edit any item; a manager may create and edit items that
// belong only to an outlet they manage.
func (s *Service) SaveItem(ctx context.Context, id string, in ItemInput) (string, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return "", err
	}
	if err := in.validate(); err != nil {
		return "", err
	}
	if id == "" {
		if in.OutletID != "" {
			b, err := s.outlets.OutletBusiness(ctx, in.OutletID)
			if err != nil || b != sc.BusinessID || !sc.Allows(in.OutletID) {
				return "", access.ErrForbidden
			}
		} else if !sc.IsAdmin() {
			return "", access.ErrForbidden
		}
	} else {
		var outletID string
		err := s.pool.QueryRow(ctx, `select coalesce(outlet_id, '') from catalog.item where id = $1 and business_id = $2 and archived_at is null`,
			id, sc.BusinessID).Scan(&outletID)
		if db.IsNoRows(err) {
			return "", httpx.ErrNotFound
		}
		if err != nil {
			return "", err
		}
		if !sc.IsAdmin() && (outletID == "" || !sc.Allows(outletID)) {
			return "", access.ErrForbidden
		}
	}
	if in.CategoryID != "" {
		var n int
		_ = s.pool.QueryRow(ctx, `select count(*) from catalog.category where id = $1 and business_id = $2`, in.CategoryID, sc.BusinessID).Scan(&n)
		if n == 0 {
			return "", httpx.BadRequest("category_id is not a category of this business")
		}
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if id == "" {
			id = ids.New("itm")
			if _, err := tx.Exec(ctx, `
				insert into catalog.item (id, business_id, outlet_id, category_id, name, description, base_price, sort)
				values ($1, $2, nullif($3, ''), nullif($4, ''), $5, $6, $7, $8)`,
				id, sc.BusinessID, in.OutletID, in.CategoryID, in.Name, in.Description, in.BasePrice, in.Sort); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `
				update catalog.item set category_id = nullif($2, ''), name = $3, description = $4, base_price = $5, sort = $6, updated_at = now()
				where id = $1`, id, in.CategoryID, in.Name, in.Description, in.BasePrice, in.Sort); err != nil {
				return err
			}
		}
		if err := preserveOptions(ctx, tx, id, in.OptionGroups); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from catalog.option_group where item_id = $1`, id); err != nil {
			return err
		}
		for gi, g := range in.OptionGroups {
			gid := ids.New("opg")
			if _, err := tx.Exec(ctx, `insert into catalog.option_group (id, item_id, name, min_select, max_select, sort) values ($1, $2, $3, $4, $5, $6)`,
				gid, id, strings.TrimSpace(g.Name), g.MinSelect, g.MaxSelect, gi); err != nil {
				return err
			}
			for oi, o := range g.Options {
				if strings.TrimSpace(o.Name) == "" {
					return httpx.BadRequest("options need a name")
				}
				if _, err := tx.Exec(ctx, `insert into catalog.option (id, group_id, name, price_delta, sort) values ($1, $2, $3, $4, $5)`,
					o.ID, gid, strings.TrimSpace(o.Name), o.PriceDelta, oi); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return id, err
}

// ArchiveItem removes an item from menus. Past orders keep their snapshot.
func (s *Service) ArchiveItem(ctx context.Context, id string) error {
	sc, err := access.RequireAdmin(ctx)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `update catalog.item set archived_at = now() where id = $1 and business_id = $2 and archived_at is null`, id, sc.BusinessID)
	if err == nil && tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	return err
}

type OutletOverride struct {
	Price     *int64 `json:"price"` // null = use the base price
	Hidden    bool   `json:"hidden"`
	Available bool   `json:"available"`
}

// SetOutletOverride sets an item's price, visibility and stock at an outlet
// (managers for their outlets).
func (s *Service) SetOutletOverride(ctx context.Context, itemID, outletID string, in OutletOverride) error {
	sc, err := access.RequireOutlet(ctx, outletID)
	if err != nil {
		return err
	}
	if in.Price != nil && (*in.Price < 0 || *in.Price > 100_000_000) {
		return httpx.BadRequest("price is out of range")
	}
	var n int
	_ = s.pool.QueryRow(ctx, `select count(*) from catalog.item where id = $1 and business_id = $2 and archived_at is null`, itemID, sc.BusinessID).Scan(&n)
	if n == 0 {
		return httpx.ErrNotFound
	}
	_, err = s.pool.Exec(ctx, `
		insert into catalog.outlet_item (item_id, outlet_id, price, hidden, available, sold_out_at)
		values ($1, $2, $3, $4, $5, case when $5 then null else now() end)
		on conflict (item_id, outlet_id) do update set price = excluded.price, hidden = excluded.hidden, available = excluded.available,
			sold_out_at = case when excluded.available then null else coalesce(catalog.outlet_item.sold_out_at, now()) end`,
		itemID, outletID, in.Price, in.Hidden, in.Available)
	return err
}

// SetAvailable marks an item sold out or back in stock at an outlet (the
// cashier can do this from the app).
func (s *Service) SetAvailable(ctx context.Context, businessID, outletID, itemID string, available bool) error {
	var n int
	_ = s.pool.QueryRow(ctx, `select count(*) from catalog.item where id = $1 and business_id = $2 and archived_at is null`, itemID, businessID).Scan(&n)
	if n == 0 {
		return httpx.ErrNotFound
	}
	_, err := s.pool.Exec(ctx, `
		insert into catalog.outlet_item (item_id, outlet_id, available, sold_out_at)
		values ($1, $2, $3, case when $3 then null else now() end)
		on conflict (item_id, outlet_id) do update set available = excluded.available,
			sold_out_at = case when excluded.available then null else coalesce(catalog.outlet_item.sold_out_at, now()) end`,
		itemID, outletID, available)
	return err
}

// --- pricing for orders -------------------------------------------------

// LineRequest is one line the client wants to buy.
type LineRequest struct {
	ItemID    string   `json:"item_id"`
	Qty       int      `json:"qty"`
	OptionIDs []string `json:"option_ids"`
	Note      string   `json:"note"`
}

// PricedOption is a chosen option snapshot.
type PricedOption struct {
	ID         string `json:"id,omitempty"`
	Group      string `json:"group"`
	Name       string `json:"name"`
	PriceDelta int64  `json:"price_delta"`
}

// PricedLine is a line priced by the server from the current menu.
type PricedLine struct {
	ItemID    string         `json:"item_id"`
	Name      string         `json:"name"`
	UnitPrice int64          `json:"unit_price"` // item price + options
	Qty       int            `json:"qty"`
	Options   []PricedOption `json:"options"`
	Note      string         `json:"note,omitempty"`
	LineTotal int64          `json:"line_total"`
}

var errSoldOut = httpx.NewError(http.StatusConflict, "sold_out", "an item is sold out")

// Price prices lines at an outlet from the current menu. Client prices
// are never trusted.
func (s *Service) Price(ctx context.Context, businessID, outletID string, lines []LineRequest) ([]PricedLine, error) {
	if len(lines) == 0 || len(lines) > 100 {
		return nil, httpx.BadRequest("an order needs 1 to 100 lines")
	}
	m, err := s.MenuFor(ctx, businessID, outletID, false)
	if err != nil {
		return nil, err
	}
	items := map[string]Item{}
	for _, it := range m.Items {
		items[it.ID] = it
	}
	out := make([]PricedLine, 0, len(lines))
	for _, l := range lines {
		it, ok := items[l.ItemID]
		if !ok {
			return nil, httpx.NewError(http.StatusConflict, "item_unavailable", "an item is no longer on the menu")
		}
		if !it.Available {
			return nil, httpx.NewError(errSoldOut.Status, errSoldOut.Code, it.Name+" is sold out")
		}
		if l.Qty < 1 || l.Qty > 999 {
			return nil, httpx.BadRequest("qty must be 1 to 999")
		}
		chosen := map[string]bool{}
		for _, o := range l.OptionIDs {
			chosen[o] = true
		}
		pl := PricedLine{ItemID: it.ID, Name: it.Name, Qty: l.Qty, UnitPrice: it.Price, Options: []PricedOption{}, Note: strings.TrimSpace(l.Note)}
		used := 0
		for _, g := range it.OptionGroups {
			n := 0
			for _, o := range g.Options {
				if chosen[o.ID] {
					n++
					used++
					pl.UnitPrice += o.PriceDelta
					pl.Options = append(pl.Options, PricedOption{ID: o.ID, Group: g.Name, Name: o.Name, PriceDelta: o.PriceDelta})
				}
			}
			if n < g.MinSelect || n > g.MaxSelect {
				return nil, httpx.BadRequest(it.Name + ": choose " + g.Name)
			}
		}
		if used != len(chosen) {
			return nil, httpx.BadRequest(it.Name + ": unknown option")
		}
		if pl.UnitPrice < 0 {
			pl.UnitPrice = 0
		}
		pl.LineTotal = pl.UnitPrice * int64(pl.Qty)
		out = append(out, pl)
	}
	return out, nil
}
