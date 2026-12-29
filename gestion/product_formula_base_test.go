package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProductFormulaBasePersistsAndPreservesOtherData(t *testing.T) {
	s, dir := testServer(t)
	before := s.store.snapshot()
	product := *findProduct(&before, "seed-tecnofung")
	form := productForm(product)
	text := "Variante de ejemplo\nComponente de prueba: 20 %\nResto: pendiente\n<script>texto</script>"
	form.Set("formula_base", text)
	if w := req(s, "POST", "/product-save", form, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	after := s.store.snapshot()
	saved := findProduct(&after, product.ID)
	if saved.FormulaBase != text {
		t.Fatal("formula not saved")
	}
	oldAccounts, _ := json.Marshal(before.Accounts)
	newAccounts, _ := json.Marshal(after.Accounts)
	oldMovements, _ := json.Marshal(before.Movements)
	newMovements, _ := json.Marshal(after.Movements)
	if string(oldAccounts) != string(newAccounts) || string(oldMovements) != string(newMovements) {
		t.Fatal("unrelated data changed")
	}
	if len(after.Audits) != 1 || after.Audits[0].AfterProduct.FormulaBase != text {
		t.Fatal("missing formula audit")
	}
	if w := req(s, "GET", "/product?id="+product.ID, nil, true); w.Code != 200 || !strings.Contains(w.Body.String(), "Fórmula base") || strings.Contains(w.Body.String(), "<script>texto</script>") {
		t.Fatal("reference not safely displayed")
	}
	// Legacy product forms must not silently clear the new field.
	legacyForm := productForm(*saved)
	legacyForm.Set("notes", "Updated separately")
	if w := req(s, "POST", "/product-save", legacyForm, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	s.store.sql.Close()
	loaded, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer loaded.sql.Close()
	if findProduct(&loaded.db, product.ID).FormulaBase != text {
		t.Fatal("formula lost on restart or legacy save")
	}
	s.store = loaded
	w := req(s, "GET", "/product-new?from="+product.ID, nil, true)
	if w.Code != 200 || strings.Contains(w.Body.String(), "Componente de prueba: 20 %") {
		t.Fatal("reference copied into another variant")
	}
}
func TestProductFormulaBaseValidationAndConflict(t *testing.T) {
	s, _ := testServer(t)
	d := s.store.snapshot()
	p := *findProduct(&d, "seed-tecnofung")
	v := productForm(p)
	v.Set("formula_base", strings.Repeat("x", 12001))
	if w := req(s, "POST", "/product-save", v, true); w.Code != 400 {
		t.Fatal("oversize reference accepted")
	}
	v.Set("formula_base", "Example reference")
	if w := req(s, "POST", "/product-save", v, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	v.Set("formula_base", "Stale overwrite")
	if w := req(s, "POST", "/product-save", v, true); w.Code != 400 {
		t.Fatal("stale overwrite accepted")
	}
	d = s.store.snapshot()
	if findProduct(&d, p.ID).FormulaBase != "Example reference" {
		t.Fatal("conflict lost reference")
	}
}
