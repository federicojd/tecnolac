package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func productForm(p Product) url.Values {
	v := url.Values{"csrf": {"valid-csrf"}, "id": {p.ID}, "revision": {"0"}, "name": {p.Name}, "family": {p.Family}, "variant": {p.Variant}, "code": {p.Code}, "form": {p.Form}, "manufacturing": {p.Manufacturing}, "description": {p.Description}, "use": {p.Use}, "application": {p.Application}, "presentation": {p.Presentation}, "unit": {p.Unit}, "antimold": {p.Antimold}, "natamycin": {p.Natamycin}, "status": {p.Status}, "notes": {p.Notes}, "pending": {p.Pending}}
	if p.Revision > 0 {
		v.Set("revision", itoa(p.Revision))
	}
	return v
}
func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }
func newTestProduct() Product {
	return Product{ID: strings.Repeat("1", 32), Name: "Producto prueba", Family: "Nueva familia", Status: "draft", Form: "Polvo", Unit: "sin definir", Antimold: "pending", Natamycin: "no", Pending: "Confirmar la variante"}
}
func TestProductSeedAndMigrationPreserveLegacyAccounts(t *testing.T) {
	s, dir := testServer(t)
	before := s.store.snapshot()
	if len(before.Products) != 10 || !before.ProductsSeeded {
		t.Fatal("missing initial catalog")
	}
	for _, p := range before.Products {
		if p.Status != "draft" || p.Pending == "" || p.Code != "" {
			t.Fatal("seed assumed confirmed data")
		}
	}
	cil := findProduct(&before, "seed-gel-mvp-cilindro")
	if cil == nil || cil.Natamycin != "no" || cil.Antimold != "pending" {
		t.Fatal("natamycin incorrectly equated with antimold")
	}
	legacy := before
	legacy.Products = nil
	legacy.ProductsSeeded = false
	b, _ := json.Marshal(legacy)
	os.WriteFile(filepath.Join(dir, "cuentas.json"), b, 0600)
	loaded, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	if len(loaded.db.Products) != 10 || len(loaded.db.Accounts) != 1 || len(loaded.db.Movements) != 1 {
		t.Fatal("migration lost account data")
	}
	s.store = loaded
	p := loaded.db.Products[0]
	p.Notes = "Dato corregido"
	p.Status = "archived"
	if w := req(s, "POST", "/product-save", productForm(p), true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	again, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	p2 := findProduct(&again.db, p.ID)
	if p2.Notes != "Dato corregido" || p2.Status != "archived" || len(again.db.Products) != 10 {
		t.Fatal("seed overwrote saved products")
	}
	b1, _ := json.Marshal(before.Accounts)
	b2, _ := json.Marshal(again.db.Accounts)
	if string(b1) != string(b2) {
		t.Fatal("account changed while editing product")
	}
	b1, _ = json.Marshal(before.Movements)
	b2, _ = json.Marshal(again.db.Movements)
	if string(b1) != string(b2) {
		t.Fatal("ledger changed while editing product")
	}
}
func TestProductCreateEditConflictAndArchive(t *testing.T) {
	s, dir := testServer(t)
	p := newTestProduct()
	v := productForm(p)
	for i := 0; i < 2; i++ {
		if w := req(s, "POST", "/product-save", v, true); w.Code != 303 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	d := s.store.snapshot()
	if len(d.Products) != 11 || len(d.Audits) != 1 {
		t.Fatal("duplicate product created")
	}
	p = *findProduct(&d, p.ID)
	p.Code = "TG-01"
	p.Notes = "Presentación confirmada más adelante"
	v = productForm(p)
	if w := req(s, "POST", "/product-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	v.Set("notes", "Texto escrito en una pestaña anterior")
	w := req(s, "POST", "/product-save", v, true)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Texto escrito en una pestaña anterior") {
		t.Fatal("conflict lost entered data")
	}
	d = s.store.snapshot()
	p = *findProduct(&d, p.ID)
	if p.Notes == v.Get("notes") {
		t.Fatal("stale overwrite accepted")
	}
	if len(d.Audits) != 2 || d.Audits[1].BeforeProduct == nil || d.Audits[1].AfterProduct == nil {
		t.Fatal("incomplete product audit")
	}
	p.Status = "archived"
	if w = req(s, "POST", "/product-save", productForm(p), true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d = s.store.snapshot()
	if len(filterProducts(d.Products, "Producto prueba", "", "")) != 0 || len(filterProducts(d.Products, "Producto prueba", "", "archived")) != 1 {
		t.Fatal("archive filter failed")
	}
	p = *findProduct(&d, p.ID)
	p.Status = "draft"
	if w = req(s, "POST", "/product-save", productForm(p), true); w.Code != 303 {
		t.Fatal("restore failed", w.Body.String())
	}
	loaded, e := openStore(dir)
	if e != nil || findProduct(&loaded.db, p.ID).Status != "draft" {
		t.Fatal("product not persisted", e)
	}
}
func TestProductValidationAndAuthentication(t *testing.T) {
	s, _ := testServer(t)
	p := newTestProduct()
	for _, route := range []string{"/products", "/product?id=seed-tecnoplast", "/product-new", "/product-source"} {
		if w := req(s, "GET", route, nil, false); w.Code != 303 {
			t.Fatal("unauthenticated access", route)
		}
	}
	v := productForm(p)
	v.Del("csrf")
	if w := req(s, "POST", "/product-save", v, true); w.Code != 403 {
		t.Fatal("CSRF accepted")
	}
	p.Status = "active"
	w := req(s, "POST", "/product-save", productForm(p), true)
	if w.Code != 400 {
		t.Fatal("pending product marked reviewed")
	}
	p.Pending = ""
	p.Code = "UNICO"
	if w = req(s, "POST", "/product-save", productForm(p), true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	p.ID = strings.Repeat("2", 32)
	p.Code = "unico"
	if w = req(s, "POST", "/product-save", productForm(p), true); w.Code != 400 {
		t.Fatal("duplicate code accepted")
	}
	p.Code = ""
	p.Form = "unexpected"
	if w = req(s, "POST", "/product-save", productForm(p), true); w.Code != 400 {
		t.Fatal("invalid enum accepted")
	}
}
func TestProductRoutesEscapingAndDuplicateVariant(t *testing.T) {
	s, _ := testServer(t)
	d := s.store.snapshot()
	p := d.Products[0]
	p.Name = "<script>alert(1)</script>"
	if w := req(s, "POST", "/product-save", productForm(p), true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	for _, route := range []string{"/products", "/products?family=Tecnogel&q=Premium", "/product?id=" + p.ID, "/product?id=" + p.ID + "&edit=1", "/product-new", "/product-new?from=" + p.ID, "/audit"} {
		w := req(s, "GET", route, nil, true)
		if w.Code != 200 || strings.Contains(w.Body.String(), "<script>") {
			t.Fatal("invalid product render", route, w.Code, w.Body.String())
		}
	}
	w := req(s, "GET", "/product-new?from="+p.ID, nil, true)
	if !strings.Contains(w.Body.String(), `name="from" value="`+p.ID+`"`) {
		t.Fatal("duplicate lost source link")
	}
	if w = req(s, "GET", "/product?id=missing", nil, true); w.Code != 404 {
		t.Fatal("unknown product not 404")
	}
	w = req(s, "GET", "/backup", nil, true)
	var backup Database
	if e := json.Unmarshal(w.Body.Bytes(), &backup); e != nil || len(backup.Products) != 10 {
		t.Fatal("backup omits catalog", e)
	}
}
