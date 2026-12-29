package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestStockProductionLifecycle(t *testing.T) {
	s, dir := testServer(t)
	if len(stockRows(s.store.snapshot())) != 0 {
		t.Fatal("stock invented without production")
	}
	id := strings.Repeat("a", 32)
	v := productionForm(id, "0007-A")
	v.Set("quantity", "100,125")
	for i := 0; i < 2; i++ {
		if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	rows := stockRows(s.store.snapshot())
	if len(rows) != 1 || rows[0].Quantity != 100125 || rows[0].Lot != "0007-A" || len(rows[0].Sources) != 1 {
		t.Fatal("wrong stock or duplicated replay", rows)
	}
	v.Set("revision", "1")
	v.Set("quantity", "90,5")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	rows = stockRows(s.store.snapshot())
	if rows[0].Quantity != 90500 {
		t.Fatal("production edit not reflected")
	}
	v.Set("revision", "2")
	v.Set("lot", "0008-B")
	v.Set("unit", "L")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	rows = stockRows(s.store.snapshot())
	if len(rows) != 1 || rows[0].Lot != "0008-B" || rows[0].Unit != "L" {
		t.Fatal("old lot/unit retained after correction")
	}
	loaded, e := openStore(dir)
	if e != nil || stockRows(loaded.db)[0].Quantity != 90500 {
		t.Fatal("stock lost across restart", e)
	}
	void := url.Values{"csrf": {"valid-csrf"}, "id": {id}, "revision": {"3"}, "reason": {"Producción de prueba anulada"}}
	if w := req(s, "POST", "/production-void", void, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	if len(stockRows(s.store.snapshot())) != 0 {
		t.Fatal("void production still included")
	}
	if len(s.store.snapshot().Production) != 1 {
		t.Fatal("void erased traceability")
	}
}
func TestStockProductCorrectionAndCatalogChanges(t *testing.T) {
	s, _ := testServer(t)
	v := productionForm(strings.Repeat("b", 32), "LOTE-1")
	req(s, "POST", "/production-save", v, true)
	v.Set("revision", "1")
	v.Set("product_id", "seed-tecnoplast")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	rows := stockRows(s.store.snapshot())
	if len(rows) != 1 || rows[0].ProductID != "seed-tecnoplast" {
		t.Fatal("stock left under previous product")
	}
	s.store.change(func(d *Database) error {
		p := findProduct(d, "seed-tecnoplast")
		p.Name = "Nombre nuevo"
		p.Status = "archived"
		return nil
	})
	d := s.store.snapshot()
	rows = stockRows(d)
	if rows[0].ProductName != "Nombre nuevo" || rows[0].ProductStatus != "archived" || rows[0].Quantity != 125375 {
		t.Fatal("catalog rename/archive affected stock quantity")
	}
	if d.Production[0].ProductName != "Tecnoplast" {
		t.Fatal("production snapshot changed")
	}
	if len(stockFilter(rows, "Tecnoplast", "", "", "")) != 1 {
		t.Fatal("search by original name failed")
	}
}
func TestStockAggregationKeepsProductsLotsAndUnitsSeparate(t *testing.T) {
	d := Database{Products: []Product{{ID: "one", Name: "Producto uno"}, {ID: "two", Name: "Producto dos"}}, Production: []Production{
		{ID: "a", ProductID: "one", Lot: "001", Unit: "kg", Quantity: 125, Date: "2026-12-01"},
		{ID: "b", ProductID: "one", Lot: "001", Unit: "kg", Quantity: 250, Date: "2026-12-02"},
		{ID: "c", ProductID: "one", Lot: "002", Unit: "L", Quantity: 1000, Date: "2026-12-03"},
		{ID: "d", ProductID: "two", Lot: "001", Unit: "kg", Quantity: 3000, Date: "2026-12-04"},
		{ID: "e", ProductID: "one", Lot: "003", Unit: "kg", Quantity: 99000, Voided: true},
	}}
	rows := stockRows(d)
	if len(rows) != 3 {
		t.Fatal("lots/products merged")
	}
	match := stockFilter(rows, "", "one", "001", "kg")
	if len(match) != 1 || match[0].Quantity != 375 || len(match[0].Sources) != 2 || match[0].FirstDate != "2026-12-01" || match[0].LastDate != "2026-12-02" {
		t.Fatal("bad lot rollup", match)
	}
	summary, totals := stockSummary(rows)
	if len(summary) != 2 || len(totals) != 2 || totals[0].Quantity != 3375 || totals[1].Quantity != 1000 {
		t.Fatal("unit totals wrong", totals)
	}
	for _, p := range summary {
		if p.ProductID == "one" && (p.Lots != 2 || len(p.Quantities) != 2) {
			t.Fatal("product units mixed")
		}
	}
}
func TestStockReadOnlyRoutesAuthAndExport(t *testing.T) {
	s, _ := testServer(t)
	v := productionForm(strings.Repeat("c", 32), "LOTE-CSV")
	req(s, "POST", "/production-save", v, true)
	before := s.store.snapshot()
	q := "product=seed-gel-bm&lot=LOTE-CSV&unit=kg"
	routes := []string{"/stock", "/stock?view=products", "/stock?" + q, "/stock-lot?" + q, "/stock-export?" + q}
	for _, route := range routes {
		w := req(s, "GET", route, nil, true)
		if w.Code != 200 {
			t.Fatal(route, w.Code, w.Body.String())
		}
		w = req(s, "GET", route, nil, false)
		if w.Code != 303 {
			t.Fatal("unauthenticated stock access", route)
		}
	}
	w := req(s, "GET", "/stock-export?unit=L", nil, true)
	if strings.Contains(w.Body.String(), "LOTE-CSV") {
		t.Fatal("export ignores unit filter")
	}
	w = req(s, "GET", "/stock-export?"+q, nil, true)
	if !strings.Contains(w.Body.String(), "125,375") || !strings.Contains(w.Body.String(), strings.Repeat("c", 32)) {
		t.Fatal("export missing quantity/source")
	}
	if w = req(s, "GET", "/stock-lot?product=seed-gel-bm&lot=missing&unit=kg", nil, true); w.Code != 404 {
		t.Fatal("missing lot not 404")
	}
	after := s.store.snapshot()
	a, _ := json.Marshal(before)
	b, _ := json.Marshal(after)
	if string(a) != string(b) {
		t.Fatal("reading stock mutated database")
	}
}
