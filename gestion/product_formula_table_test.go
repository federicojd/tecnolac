package main

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestFormulaPercentPrecision(t *testing.T) {
	for _, v := range []string{"0", "100", "0,0125", "4.5678", " 20,5 "} {
		n, e := parseFormulaPercent(v)
		if e != nil || n == nil {
			t.Fatal(v, e)
		}
		again, e := parseFormulaPercent(formulaPercentText(n))
		if e != nil || *again != *n {
			t.Fatal("precision lost", v)
		}
	}
	n, e := parseFormulaPercent("")
	if e != nil || n != nil {
		t.Fatal("unknown changed to zero")
	}
	for _, v := range []string{"-1", "100,0001", "1,23456", "1e2", "NaN", "5%", "999999999999999999999999"} {
		if _, e := parseFormulaPercent(v); e == nil {
			t.Fatal("invalid percent accepted", v)
		}
	}
}
func TestFormulaTableMigrationEditPersistenceAndLegacyForms(t *testing.T) {
	s, dir := testServer(t)
	d := s.store.snapshot()
	p := *findProduct(&d, "seed-tecnofung")
	reference := "REFERENCE\nABC · Sample base: 40,125 %\nSin código visible · Unknown sample: pending\nOriginal observations unchanged."
	f := productForm(p)
	f.Set("formula_base", reference)
	if w := req(s, "POST", "/product-save", f, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	d = s.store.snapshot()
	p = *findProduct(&d, p.ID)
	components := productFormulaComponents(p)
	if len(components) != 2 || *components[0].Percent != 401250 || components[1].Percent != nil || components[1].Code != "" {
		t.Fatal(components)
	}
	f = productForm(p)
	f.Set("formula_table", "yes")
	f["formula_code"] = []string{"ABC", "", "NEW", ""}
	f["formula_name"] = []string{"Edited base", "Pending component", "Added component", ""}
	f["formula_percent"] = []string{"50,0125", "", "20", ""}
	if w := req(s, "POST", "/product-save", f, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	d = s.store.snapshot()
	p = *findProduct(&d, p.ID)
	if !p.FormulaComponentsSet || len(p.FormulaComponents) != 3 || p.FormulaComponents[1].Percent != nil || p.FormulaBase != reference {
		t.Fatal("table or reference lost", p)
	}
	f = productForm(p)
	f.Set("notes", "Legacy edit")
	if w := req(s, "POST", "/product-save", f, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	s.store.sql.Close()
	loaded, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer loaded.sql.Close()
	s.store = loaded
	p = *findProduct(&loaded.db, p.ID)
	if len(p.FormulaComponents) != 3 || *p.FormulaComponents[0].Percent != 500125 || p.FormulaBase != reference {
		t.Fatal("restart lost data")
	}
	w := req(s, "GET", "/product?id="+p.ID, nil, true)
	if !strings.Contains(w.Body.String(), "50,0125 %") || !strings.Contains(w.Body.String(), "Sin confirmar") {
		t.Fatal("table not displayed")
	}
	w = req(s, "GET", "/product-new?from="+p.ID, nil, true)
	if strings.Contains(w.Body.String(), "Edited base") {
		t.Fatal("components copied to variant")
	}
	before := s.store.snapshot()
	b1, _ := json.Marshal(before.Movements)
	b2, _ := json.Marshal(d.Movements)
	if string(b1) != string(b2) {
		t.Fatal("table edit changed ledger")
	}
	// Removing all rows is explicit and must not resurrect the original reference.
	f = productForm(p)
	f.Set("formula_table", "yes")
	f["formula_code"] = []string{"ABC"}
	f["formula_name"] = []string{"Edited base"}
	f["formula_percent"] = []string{"50,0125"}
	f["formula_remove"] = []string{"0"}
	if w := req(s, "POST", "/product-save", f, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	d = s.store.snapshot()
	p = *findProduct(&d, p.ID)
	if len(productFormulaComponents(p)) != 0 || p.FormulaBase != reference {
		t.Fatal("deleted rows resurrected")
	}
}
func TestFormulaTableValidation(t *testing.T) {
	for _, f := range []url.Values{
		{"formula_code": {"A", "B"}, "formula_name": {"A", "B"}, "formula_percent": {"70", "31"}},
		{"formula_code": {"A"}, "formula_name": {""}, "formula_percent": {"10"}},
		{"formula_code": {"A"}, "formula_name": {"A"}, "formula_percent": {"10"}, "formula_remove": {"5"}},
		{"formula_code": {"A"}, "formula_name": {"A"}},
	} {
		if _, e := parseFormulaComponents(f); e == nil {
			t.Fatal("bad table accepted", f)
		}
	}
	s, _ := testServer(t)
	d := s.store.snapshot()
	p := *findProduct(&d, "seed-tecnofung")
	f := productForm(p)
	f.Set("formula_table", "yes")
	f["formula_code"] = []string{"A"}
	f["formula_name"] = []string{"Keep my component"}
	f["formula_percent"] = []string{"101"}
	before, _ := json.Marshal(s.store.snapshot())
	w := req(s, "POST", "/product-save", f, true)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Keep my component") || !strings.Contains(w.Body.String(), `value="101"`) {
		t.Fatal("invalid form lost draft", w.Code, w.Body.String())
	}
	after, _ := json.Marshal(s.store.snapshot())
	if string(before) != string(after) {
		t.Fatal("invalid edit changed records")
	}
}
