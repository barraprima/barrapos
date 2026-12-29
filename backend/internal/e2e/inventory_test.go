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
