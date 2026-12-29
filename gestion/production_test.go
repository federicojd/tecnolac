package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"time"
)

func productionForm(id, lot string) url.Values {
	return url.Values{"csrf": {"valid-csrf"}, "id": {id}, "revision": {"0"}, "product_id": {"seed-gel-bm"}, "date": {time.Now().Format("2006-01-02")}, "lot": {lot}, "quantity": {"125,375"}, "unit": {"kg"}, "notes": {"Producción de prueba"}}
}
func TestQuantityExactAndUnambiguous(t *testing.T) {
	for v, n := range map[string]int64{"0,001": 1, "125,375": 125375, "1.234,567": 1234567, "125.5": 125500, "1000": 1000000, "1,250": 1250} {
		got, e := parseQuantity(v)
		if e != nil || got != n {
			t.Fatal(v, got, e)
		}
	}
	for _, v := range []string{"0", "-2", "NaN", "1e5", "1.234", "125,1234", "1.23,500", "1..000,00", "0,000", "99999999999999"} {
		if _, e := parseQuantity(v); e == nil {
			t.Fatal("invalid quantity accepted", v)
		}
	}
	for _, n := range []int64{1, 1000, 125375, 1000000, 1234567} {
		got, e := parseQuantity(quantityInput(n))
		if e != nil || got != n {
			t.Fatal("quantity edit round-trip failed", n, e)
		}
	}
}
func TestProductionCreatePersistIdempotenceAndLedgerIsolation(t *testing.T) {
	s, dir := testServer(t)
	before := s.store.snapshot()
	id := strings.Repeat("3", 32)
	v := productionForm(id, "0001-A")
	for i := 0; i < 2; i++ {
		w := req(s, "POST", "/production-save", v, true)
		if w.Code != 303 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	d := s.store.snapshot()
	if len(d.Production) != 1 || len(d.Audits) != 1 {
		t.Fatal("duplicate production")
	}
	row := d.Production[0]
	if row.ProductName != "Tecnogel BM" || row.Quantity != 125375 || row.Lot != "0001-A" || row.Revision != 1 || row.ProductStatus != "draft" {
		t.Fatal("invalid record", row)
	}
	loaded, e := openStore(dir)
	if e != nil || len(loaded.db.Production) != 1 || loaded.db.Production[0].Quantity != 125375 {
		t.Fatal("production not persisted", e)
	}
	a, _ := json.Marshal(before.Accounts)
	b, _ := json.Marshal(d.Accounts)
	if string(a) != string(b) {
		t.Fatal("accounts changed")
	}
	a, _ = json.Marshal(before.Movements)
	b, _ = json.Marshal(d.Movements)
	if string(a) != string(b) {
		t.Fatal("ledger changed")
	}
	a, _ = json.Marshal(before.Products)
	b, _ = json.Marshal(d.Products)
	if string(a) != string(b) {
		t.Fatal("catalog changed")
	}
	w := req(s, "GET", "/backup", nil, true)
	var backup Database
	if e = json.Unmarshal(w.Body.Bytes(), &backup); e != nil || len(backup.Production) != 1 {
		t.Fatal("backup omits production", e)
	}
}
func TestProductionValidation(t *testing.T) {
	cases := map[string]struct{ field, value string }{"no product": {"product_id", "missing"}, "no date": {"date", ""}, "future": {"date", time.Now().AddDate(0, 0, 1).Format("2006-01-02")}, "no lot": {"lot", "  "}, "lot newline": {"lot", "A\nB"}, "zero quantity": {"quantity", "0"}, "no unit": {"unit", ""}}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s, _ := testServer(t)
			v := productionForm(strings.Repeat("4", 32), "LOTE-1")
			v.Set(tc.field, tc.value)
			w := req(s, "POST", "/production-save", v, true)
			if w.Code != 400 || len(s.store.snapshot().Production) != 0 {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
	s, _ := testServer(t)
	v := productionForm(strings.Repeat("4", 32), "LOTE-1")
	v.Set("unit", "unidad")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 400 {
		t.Fatal("fractional units accepted")
	}
	v.Set("quantity", "10")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	v.Set("id", strings.Repeat("5", 32))
	v.Set("lot", "lote-1")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 400 {
		t.Fatal("duplicate product/lot accepted")
	}
	v.Set("product_id", "seed-tecnoplast")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
		t.Fatal("same lot for different product refused", w.Body.String())
	}
}
func TestProductionEditSnapshotConflictAndVoid(t *testing.T) {
	s, _ := testServer(t)
	id := strings.Repeat("6", 32)
	v := productionForm(id, "TEST-001")
	req(s, "POST", "/production-save", v, true)
	s.store.change(func(d *Database) error { p := findProduct(d, "seed-gel-bm"); p.Name = "Nombre nuevo"; return nil })
	v.Set("revision", "1")
	v.Set("quantity", "200")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d := s.store.snapshot()
	if d.Production[0].ProductName != "Tecnogel BM" || d.Production[0].Quantity != 200000 {
		t.Fatal("product snapshot overwritten")
	}
	v.Set("quantity", "300")
	w := req(s, "POST", "/production-save", v, true)
	if w.Code != 400 || !strings.Contains(w.Body.String(), `value="300"`) {
		t.Fatal("stale overwrite or lost draft", w.Code, w.Body.String())
	}
	void := url.Values{"csrf": {"valid-csrf"}, "id": {id}, "revision": {"2"}, "reason": {"Error de carga"}}
	if w = req(s, "POST", "/production-void", void, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d = s.store.snapshot()
	if !d.Production[0].Voided || len(productionTotals(d.Production)) != 0 || len(productionFilters(d.Production, "", "", "", "", "")) != 0 {
		t.Fatal("void still counted")
	}
	if d.Audits[len(d.Audits)-1].BeforeProduction == nil || d.Audits[len(d.Audits)-1].AfterProduction == nil {
		t.Fatal("missing audit snapshots")
	}
	v.Set("revision", "3")
	if w = req(s, "POST", "/production-save", v, true); w.Code != 400 {
		t.Fatal("voided production editable")
	}
	v.Set("revision", "0")
	v.Set("id", strings.Repeat("7", 32))
	if w = req(s, "POST", "/production-save", v, true); w.Code != 303 {
		t.Fatal("voided lot cannot be reused", w.Body.String())
	}
}
func TestProductionFiltersTotalsAndRoutes(t *testing.T) {
	s, _ := testServer(t)
	for i, unit := range []string{"kg", "L", "unidad"} {
		v := productionForm(strings.Repeat(itoa(i+1), 32), "FILTRO-"+unit)
		v.Set("unit", unit)
		v.Set("quantity", "10")
		if w := req(s, "POST", "/production-save", v, true); w.Code != 303 {
			t.Fatal(w.Body.String())
		}
	}
	d := s.store.snapshot()
	totals := productionTotals(d.Production)
	if len(totals) != 3 {
		t.Fatal("units mixed")
	}
	for _, total := range totals {
		if total.Quantity != 10000 {
			t.Fatal(total)
		}
	}
	if len(productionFilters(d.Production, "FILTRO-kg", "", "", "", "")) != 1 {
		t.Fatal("lot search failed")
	}
	id := d.Production[0].ID
	for _, route := range []string{"/production", "/production?from=2000-01-01&to=2099-12-31", "/production-new", "/production-new?product=seed-gel-bm", "/production-record?id=" + id, "/production-record?id=" + id + "&edit=1", "/production-export", "/audit"} {
		w := req(s, "GET", route, nil, true)
		if w.Code != 200 {
			t.Fatal(route, w.Code, w.Body.String())
		}
		w = req(s, "GET", route, nil, false)
		if w.Code != 303 {
			t.Fatal("unauthenticated production access", route)
		}
	}
	if w := req(s, "GET", "/production?from=bad", nil, true); w.Code != 400 {
		t.Fatal("invalid dates accepted")
	}
	v := productionForm(strings.Repeat("8", 32), "CSRF")
	v.Del("csrf")
	if w := req(s, "POST", "/production-save", v, true); w.Code != 403 {
		t.Fatal("CSRF missing")
	}
	v.Set("csrf", "valid-csrf")
	s.store.change(func(d *Database) error { findProduct(d, "seed-gel-bm").Status = "archived"; return nil })
	if w := req(s, "POST", "/production-save", v, true); w.Code != 400 {
		t.Fatal("archived product accepted")
	}
}
