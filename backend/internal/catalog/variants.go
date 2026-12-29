package catalog

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// Both recipe edits and order pricing synchronize on the parent product.
func lockOwner(ctx context.Context, tx pgx.Tx, item, business, outlet string) (string, error) {
	var product string
	err := tx.QueryRow(ctx, `select i.id from catalog.item i
 where i.business_id=$2 and (i.outlet_id is null or i.outlet_id=$3) and i.archived_at is null
 and i.id=coalesce((select g.item_id from catalog.option o join catalog.option_group g on g.id=o.group_id where o.id=$1),$1)
 for update`, item, business, outlet).Scan(&product)
	if err == nil && product != item {
		var choice string
		err = tx.QueryRow(ctx, `select o.id from catalog.option o join catalog.option_group g on g.id=o.group_id where o.id=$1 and g.item_id=$2`, item, product).Scan(&choice)
	}
	return product, err
}

// Older editors omit IDs. Match only unambiguous, unchanged names for them.
func preserveOptions(ctx context.Context, tx pgx.Tx, id string, groups []NewOptionGroup) error {
	rows, err := tx.Query(ctx, `select o.id,g.name,o.name,
 exists(select 1 from catalog.stock where item_id=o.id) or exists(select 1 from catalog.recipe r join catalog.recipe_part p using(outlet_id,item_id) where r.item_id=o.id)
 from catalog.option o join catalog.option_group g on g.id=o.group_id where g.item_id=$1`, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	old := map[string]bool{}
	names := map[[2]string]string{}
	for rows.Next() {
		var oid, group, name string
		var tracked bool
		if err := rows.Scan(&oid, &group, &name, &tracked); err != nil {
			return err
		}
		old[oid] = tracked
		key := [2]string{group, name}
		if _, ok := names[key]; ok {
			names[key] = ""
		} else {
			names[key] = oid
		}
	}
	if rows.Err() != nil {
		return rows.Err()
	}
	for _, g := range groups {
		for j := range g.Options {
			o := &g.Options[j]
			if o.ID == "" {
				o.ID = names[[2]string{strings.TrimSpace(g.Name), strings.TrimSpace(o.Name)}]
			}
			if o.ID == "" {
				o.ID = ids.New("opt")
				continue
			}
			if _, ok := old[o.ID]; !ok {
				return httpx.BadRequest("Pilihan tidak valid atau sudah berubah.")
			}
			delete(old, o.ID)
		}
	}
	for _, protected := range old {
		if protected {
			return httpx.NewError(http.StatusConflict, "option_in_use", "Pilihan masih terhubung ke inventori. Pertahankan pilihan tersebut.")
		}
	}
	return nil
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func recipesFor(ctx context.Context, q queryer, outlet string, products []string) (map[string]recipe, error) {
	rows, err := q.Query(ctx, `select r.item_id,r.revision,r.mode,coalesce(r.source_id,''),coalesce(jsonb_object_agg(p.ingredient_id,p.quantity)
 filter(where p.ingredient_id is not null),'{}') from catalog.recipe r left join catalog.recipe_part p using(outlet_id,item_id)
 where r.outlet_id=$1 and ($2::text[] is null or r.product_id=any($2)) group by r.outlet_id,r.item_id`, outlet, products)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recipes := map[string]recipe{}
	for rows.Next() {
		var item string
		var v recipe
		if err := rows.Scan(&item, &v.Revision, &v.Mode, &v.Source, &v.Parts); err != nil {
			return nil, err
		}
		recipes[item] = v
	}
	return recipes, rows.Err()
}

var invalidCombination = httpx.NewError(409, "invalid_combination", "Kombinasi pilihan tidak sesuai dengan resep.")

// A replacement changes the base serving. Swaps remove one base ingredient
// and supply its replacement at the specified amount. Add-ons apply last.
func requirements(product string, options []string, recipes map[string]recipe) (map[string]int64, error) {
	base := recipes[product].Parts
	override := ""
	for _, id := range options {
		r := recipes[id]
		if r.Mode == "replace" && len(r.Parts) > 0 {
			if override != "" {
				return nil, invalidCombination
			}
			override = id
			base = r.Parts
		}
	}
	out := map[string]int64{product: 1}
	for k, v := range base {
		out[k] = v
	}
	for _, id := range options {
		out[id] = 1
		r := recipes[id]
		if r.Mode == "swap" {
			if out[r.Source] == 0 {
				return nil, invalidCombination
			}
			delete(out, r.Source)
		}
	}
	for _, id := range options {
		r := recipes[id]
		if r.Mode == "add" || r.Mode == "swap" {
			for k, v := range r.Parts {
				out[k] += v
			}
		}
	}
	return out, nil
}

// Preview limits use the same serving calculation as checkout. A choice is
// sold out only if no valid combination containing it can make one serving.
func (s *Service) optionAvailability(ctx context.Context, outlet string, items []Item) error {
	var products []string
	for _, it := range items {
		if len(it.OptionGroups) > 0 {
			products = append(products, it.ID)
		}
	}
	if len(products) == 0 {
		return nil
	}
	recipes, err := recipesFor(ctx, s.pool, outlet, products)
	if err != nil {
		return err
	}
	rows, err := s.pool.Query(ctx, `select item_id,sku,quantity,minimum,revision from catalog.stock where outlet_id=$1`, outlet)
	if err != nil {
		return err
	}
	defer rows.Close()
	balances := map[string]*stock{}
	for rows.Next() {
		var id string
		var v stock
		if err := rows.Scan(&id, &v.SKU, &v.Quantity, &v.Minimum, &v.Revision); err != nil {
			return err
		}
		balances[id] = &v
	}
	if rows.Err() != nil {
		return rows.Err()
	}
	for i := range items {
		it := &items[i]
		if len(it.OptionGroups) == 0 {
			continue
		}
		configured := false
		for _, g := range it.OptionGroups {
			for j := range g.Options {
				o := &g.Options[j]
				o.Stock = balances[o.ID]
				if o.Stock != nil || len(recipes[o.ID].Parts) > 0 {
					configured = true
				}
			}
		}
		if configured {
			it.HasChoiceInventory = true
			previewOptions(it, recipes, balances)
		}
	}
	return nil
}

func previewOptions(it *Item, recipes map[string]recipe, balances map[string]*stock) {
	const unlimited = int64(-1)
	best := map[string]int64{}
	it.ChoiceLimits = map[string]int64{}
	selected := []string{}
	// Cap the search for unusually large modifier menus. Checkout always
	// validates the exact set, even when we can only preview direct balances.
	budget := 8192
	var visit func(int, int, int)
	visit = func(group, index, count int) {
		budget--
		if budget < 0 {
			return
		}
		if group == len(it.OptionGroups) {
			needs, err := requirements(it.ID, selected, recipes)
			if err != nil {
				return
			}
			limit := unlimited
			for id, q := range needs {
				if v := balances[id]; v != nil && (limit == unlimited || v.Quantity/q < limit) {
					limit = v.Quantity / q
				}
			}
			// For ordinary menus expose exact limits, including impossible
			// combinations (absent key). Large menus retain per-choice bounds.
			if it.ChoiceLimits != nil {
				if len(it.ChoiceLimits) >= 256 {
					it.ChoiceLimits = nil
				} else {
					key := append([]string{}, selected...)
					sort.Strings(key)
					it.ChoiceLimits[strings.Join(key, ",")] = limit
				}
			}
			for _, id := range append(selected, it.ID) {
				if best[id] != unlimited && (limit == unlimited || limit > best[id]) {
					best[id] = limit
				}
			}
			return
		}
		g := it.OptionGroups[group]
		if count >= g.MinSelect {
			visit(group+1, 0, 0)
		}
		if count == g.MaxSelect {
			return
		}
		for i := index; i < len(g.Options) && budget >= 0; i++ {
			selected = append(selected, g.Options[i].ID)
			visit(group, i+1, count+1)
			selected = selected[:len(selected)-1]
		}
	}
	visit(0, 0, 0)
	if budget < 0 {
		it.ChoiceLimits = nil
	}
	capacity := func(id string) *int64 {
		if budget < 0 {
			if v := balances[id]; v != nil {
				return &v.Quantity
			}
			return nil
		}
		n := best[id]
		if n == unlimited {
			return nil
		}
		return &n
	}
	it.Sellable = capacity(it.ID)
	for _, g := range it.OptionGroups {
		for j := range g.Options {
			o := &g.Options[j]
			o.Sellable = capacity(o.ID)
		}
	}
}
