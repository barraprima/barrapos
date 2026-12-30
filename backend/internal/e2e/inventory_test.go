package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestInventory(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Rani", "email": "rani@inventory.test", "password": "inventory-test"})
	owner := out["token"].(string)
	biz := e.call("POST", "/v1/portal/businesses", owner, map[string]string{"name": "Kopi"}, 201)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	create := func(path, name string) string {
		return e.call("POST", base+path, owner, map[string]any{"name": name, "base_price": 20000}, 201)["id"].(string)
	}
	a, b := create("/outlets", "Tebet"), create("/outlets", "Senayan")
	e.call("POST", base+"/outlets/"+a+"/pro-trial", owner, nil, 200)
	item := create("/items", "Kopi")
	path := "/inventory/" + a + "/" + item
	adjust := func(kind string, n, rev, want int) {
		e.call("POST", base+path, owner, map[string]any{"kind": kind, "quantity": n, "minimum": 1, "revision": rev, "note": "test"}, want)
	}
	history := func() []any { return e.call("GET", base+path, owner, nil, 200)["movements"].([]any) }
	adjust("opening", 4, 0, 200)
	adjust("in", 1, 1, 200)
	adjust("in", 1, 1, 409)
	adjust("out", 6, 2, 409)
	adjust("out", 2, 2, 200)
	if it := e.call("GET", base+"/menu?outlet_id="+b, owner, nil, 200)["items"].([]any)[0].(map[string]any); it["stock"] != nil {
		t.Fatal("outlet B inherited stock")
	}
	dev, staff, _ := e.cashierLogin(owner, base, "Rina", a)
	e.app("GET", "/manage"+path, dev, staff, nil, 403)
	e.app("POST", "/shifts/open", dev, staff, map[string]any{"opening_cash": 0}, 201)
	line := map[string]any{"item_id": item, "qty": 1}
	req := map[string]any{"client_request_id": "one", "lines": []any{line, line}}
	order := e.app("POST", "/orders", dev, staff, req, 201)["id"].(string)
	e.app("POST", "/orders", dev, staff, req, 201)
	req["client_request_id"] = "two"
	e.app("POST", "/orders", dev, staff, req, 409)
	req["lines"] = []any{line}
	for range 2 {
		e.app("POST", "/orders/"+order+"/lines", dev, staff, req, 200)
	}
	if it := e.app("GET", "/menu", dev, "", nil, 200)["items"].([]any)[0].(map[string]any); it["available"] != false {
		t.Fatal("stock zero must block sales")
	}
	e.app("POST", "/orders/"+order+"/cancel", dev, staff, nil, 200)
	e.app("POST", "/orders/"+order+"/cancel", dev, staff, nil, 409)
	h := history()
	if len(h) != 6 || h[0].(map[string]any)["balance"] != float64(3) {
		t.Fatalf("unexpected history %v", h)
	}
	adjust("count", 1, 6, 200)
	// Two separate requests race to take the last unit.
	results := make(chan int, 2)
	for _, key := range []string{"third", "fourth"} {
		go func() {
			body, _ := json.Marshal(map[string]any{"client_request_id": key, "lines": []any{line}})
			r, _ := http.NewRequest("POST", e.api.URL+"/v1/app/orders", bytes.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Authorization", "Bearer "+dev)
			r.Header.Set("X-Staff-Token", staff)
			res, err := http.DefaultClient.Do(r)
			if err != nil {
				results <- 0
				return
			}
			res.Body.Close()
			results <- res.StatusCode
		}()
	}
	x, y := <-results, <-results
	if !((x == 201 && y == 409) || (x == 409 && y == 201)) || len(history()) != 8 {
		t.Fatalf("last unit: %d %d", x, y)
	}
}

func TestInventoryRecipe(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Ani", "email": "ani@inventory.test", "password": "inventory-test"})
	owner := out["token"].(string)
	biz := e.call("POST", "/v1/portal/businesses", owner, map[string]string{"name": "Kopi"}, 201)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	create := func(path, name string) string {
		return e.call("POST", base+path, owner, map[string]any{"name": name, "base_price": 20000}, 201)["id"].(string)
	}
	a, b := create("/outlets", "A"), create("/outlets", "B")
	e.call("POST", base+"/outlets/"+a+"/pro-trial", owner, nil, 200)
	p, q := create("/items", "Latte"), create("/items", "Tea")
	inv := base + "/inventory/" + a
	milk := e.call("POST", inv+"/ingredients", owner, map[string]any{"name": "Milk", "unit": "ml", "quantity": 300}, 201)["id"].(string)
	e.call("POST", inv+"/"+p, owner, map[string]any{"kind": "opening", "quantity": 5}, 200)
	recipe := map[string]any{"parts": map[string]int{milk: 150}}
	e.call("POST", base+"/inventory/"+b+"/"+p+"/recipe", owner, recipe, 400)
	for _, id := range []string{p, q} {
		e.call("POST", inv+"/"+id+"/recipe", owner, recipe, 200)
	}
	e.call("POST", inv+"/"+p+"/recipe", owner, recipe, 409)
	data := e.call("GET", inv, owner, nil, 200)
	if len(data["recipes"].(map[string]any)) != 2 || len(data["ingredients"].([]any)) != 1 {
		t.Fatal(data)
	}
	dev, staff, _ := e.cashierLogin(owner, base, "Rina", a)
	e.app("POST", "/shifts/open", dev, staff, map[string]any{"opening_cash": 0}, 201)
	lines := []map[string]any{{"item_id": p, "qty": 1}, {"item_id": q, "qty": 2}}
	req := map[string]any{"client_request_id": "milk", "lines": lines}
	e.app("POST", "/orders", dev, staff, req, 409)
	lines[1]["qty"] = 1
	order := e.app("POST", "/orders", dev, staff, req, 201)["id"].(string)
	for _, it := range e.app("GET", "/menu", dev, "", nil, 200)["items"].([]any) {
		if it.(map[string]any)["available"] != false {
			t.Fatal(it)
		}
	}
	e.call("POST", inv+"/"+p+"/recipe", owner, map[string]any{"revision": 1, "parts": map[string]int{}}, 200)
	e.app("POST", "/orders/"+order+"/cancel", dev, staff, nil, 200)
	for id, expected := range map[string]float64{milk: 300, p: 5} {
		h := e.call("GET", inv+"/"+id, owner, nil, 200)["movements"].([]any)
		if len(h) != 3 || h[0].(map[string]any)["balance"] != expected {
			t.Fatal(h)
		}
	}
}

func TestInventoryVariants(t *testing.T) {
	e := setup(t)
	type obj = map[string]any
	_, out := e.auth("/signup", map[string]string{"name": "Nina", "email": "variants@inventory.test", "password": "inventory-test"})
	owner := out["token"].(string)
	biz := e.call("POST", "/v1/portal/businesses", owner, obj{"name": "Coffee"}, 201)["id"].(string)
	base := "/v1/portal/businesses/" + biz
	outlet := e.call("POST", base+"/outlets", owner, obj{"name": "Test"}, 201)["id"].(string)
	e.call("POST", base+"/outlets/"+outlet+"/pro-trial", owner, nil, 200)
	path := base + "/inventory/" + outlet
	ingredient := func(name string) string {
		return e.call("POST", path+"/ingredients", owner, obj{"name": name, "unit": "ml", "quantity": 1000}, 201)["id"].(string)
	}
	milk, oat, coffee := ingredient("Milk"), ingredient("Oat"), ingredient("Coffee")
	product := e.call("POST", base+"/items", owner, obj{"name": "Latte", "base_price": 18000, "option_groups": []obj{
		{"name": "Size", "min_select": 1, "max_select": 1, "options": []obj{{"name": "Regular"}, {"name": "Large"}}},
		{"name": "Extra", "min_select": 0, "max_select": 2, "options": []obj{{"name": "Extra shot"}, {"name": "Oat milk"}}},
	}}, 201)["id"].(string)
	get := func() obj { return e.call("GET", path, owner, nil, 200)["items"].([]any)[0].(obj) }
	option := func(it obj, g, i int) obj { return it["option_groups"].([]any)[g].(obj)["options"].([]any)[i].(obj) }
	it := get()
	regular, large, extra, swap := option(it, 0, 0)["id"].(string), option(it, 0, 1)["id"].(string), option(it, 1, 0)["id"].(string), option(it, 1, 1)["id"].(string)
	set := func(id, mode, source string, parts map[string]int) {
		e.call("POST", path+"/"+id+"/recipe", owner, obj{"mode": mode, "parts": parts, "source": source}, 200)
	}
	set(product, "replace", "", map[string]int{milk: 150, coffee: 18})
	set(large, "replace", "", map[string]int{milk: 220, coffee: 24})
	set(extra, "add", "", map[string]int{coffee: 9})
	set(swap, "swap", milk, map[string]int{oat: 200})
	opening := obj{"kind": "opening", "quantity": 2, "sku": "LAT-L"}
	e.call("POST", path+"/"+large, owner, opening, 200)
	e.call("POST", path+"/"+regular, owner, opening, 409)
	option(it, 0, 1)["name"] = "Jumbo"
	e.call("PUT", base+"/items/"+product, owner, it, 204)
	if choice := option(get(), 0, 1); choice["id"] != large || choice["stock"].(obj)["sku"] != "LAT-L" {
		t.Fatal(choice)
	}
	it["option_groups"] = []any{}
	e.call("PUT", base+"/items/"+product, owner, it, 409)
	dev, staff, _ := e.cashierLogin(owner, base, "Rina", outlet)
	e.app("POST", "/shifts/open", dev, staff, obj{"opening_cash": 0}, 201)
	req := obj{"client_request_id": "mixed", "lines": []obj{
		{"item_id": product, "qty": 1, "option_ids": []string{regular}},
		{"item_id": product, "qty": 2, "option_ids": []string{large, extra, swap}},
	}}
	order := e.app("POST", "/orders", dev, staff, req, 201)["id"].(string)
	e.app("POST", "/orders", dev, staff, req, 201)
	req["client_request_id"] = "more"
	e.app("POST", "/orders", dev, staff, req, 409)
	menu := e.app("GET", "/menu", dev, "", nil, 200)["items"].([]any)[0].(obj)
	if menu["available"] != true || option(menu, 0, 1)["sellable"] != float64(0) {
		t.Fatal(menu)
	}
	check := func(id string, n float64) {
		h := e.call("GET", path+"/"+id, owner, nil, 200)["movements"].([]any)
		if h[0].(obj)["balance"] != n {
			t.Fatalf("expected %v got %v", n, h)
		}
	}
	check(milk, 850)
	check(oat, 600)
	check(coffee, 916)
	check(large, 0)
	e.app("POST", "/orders/"+order+"/cancel", dev, staff, nil, 200)
	check(milk, 1000)
	check(oat, 1000)
	check(coffee, 1000)
	check(large, 2)
	// Exhausting a substitute only blocks the affected option.
	e.call("POST", path+"/"+oat, owner, obj{"kind": "count", "revision": 3, "quantity": 0, "note": "opname"}, 200)
	it = get()
	if option(it, 1, 1)["sellable"] != float64(0) || option(it, 0, 0)["sellable"] == float64(0) {
		t.Fatal(it)
	}
	e.call("POST", path+"/"+swap+"/recipe", owner, obj{"revision": 1, "mode": "swap", "source": milk, "parts": obj{milk: 50}}, 400)
	e.call("POST", path+"/"+swap+"/recipe", owner, obj{"revision": 1, "parts": obj{}}, 200)
	if option(get(), 1, 1)["sellable"] == float64(0) {
		t.Fatal("cleared recipe should inherit the product")
	}
	second := e.call("POST", base+"/outlets", owner, obj{"name": "Second"}, 201)["id"].(string)
	e.call("POST", base+"/inventory/"+second+"/"+large, owner, opening, 200)
	e.call("POST", base+"/inventory/"+second+"/"+large+"/recipe", owner, obj{"parts": obj{oat: 55}}, 400)
	check(large, 2)

}

func TestInventoryImport(t *testing.T) {
	e := setup(t)
	_, out := e.auth("/signup", map[string]string{"name": "Ari", "email": "ari@import.test", "password": "inventory-test"})
	owner := out["token"].(string)
	base := "/v1/portal/businesses/" + e.call("POST", "/v1/portal/businesses", owner, map[string]string{"name": "Kopi"}, 201)["id"].(string)
	create := func(path, name string) string {
		return e.call("POST", base+path, owner, map[string]any{"name": name, "base_price": 20000}, 201)["id"].(string)
	}
	a, b := create("/outlets", "Tebet"), create("/outlets", "Senayan")
	e.call("POST", base+"/outlets/"+a+"/pro-trial", owner, nil, 200)
	item := create("/items", "Kopi")
	path := base + "/inventory/" + a
	stock := map[string]any{"kind": "opening", "quantity": 10, "revision": 0, "minimum": 1}
	recipe := map[string]any{"parts": map[string]int{"new:2": 20}, "revision": 1}
	body := map[string]any{"outlet_id": a, "ingredients": map[string]any{"new:2": map[string]any{"name": "Gula", "unit": "g", "quantity": 100}}, "stock": map[string]any{item: stock}, "recipes": map[string]any{item: recipe}}
	e.call("POST", base+"/inventory/"+b+"/import", owner, body, 400)
	e.call("POST", path+"/import", owner, body, 409)
	if len(e.call("GET", path, owner, nil, 200)["ingredients"].([]any)) != 0 {
		t.Fatal("partial import")
	}
	recipe["revision"] = 0
	e.call("POST", path+"/import", owner, body, 200)
	inv := e.call("GET", path, owner, nil, 200)
	ing := inv["ingredients"].([]any)[0].(map[string]any)["id"].(string)
	if inv["recipes"].(map[string]any)[item].(map[string]any)["parts"].(map[string]any)[ing] != float64(20) {
		t.Fatal("ingredient mapping")
	}
	delete(body, "ingredients")
	delete(body, "recipes")
	e.call("POST", path+"/import", owner, body, 409)
	stock["kind"] = "count"
	stock["revision"] = 1
	stock["quantity"] = 7
	e.call("POST", path+"/import", owner, body, 200)
	rows := e.call("GET", path+"/"+item, owner, nil, 200)["movements"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["balance"] != float64(7) {
		t.Fatal("unexpected stock count")
	}
}
