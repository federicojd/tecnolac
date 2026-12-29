package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSQLiteMigrationPreservesLegacyAndBecomesAuthoritative(t *testing.T) {
	s, _ := testServer(t)
	legacy := s.store.snapshot()
	legacy.Products[0].Notes = "Conservar esta modificación"
	legacy.Notes = []string{"Migración comprobada"}
	legacy.Sheets = []Sheet{{Name: "Original", File: "clientes.xls", Rows: 1}}
	original, _ := json.Marshal(legacy)
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "import-inicial.json"), original, 0600); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "cuentas.json"), original, 0600); e != nil {
		t.Fatal(e)
	}
	loaded, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	got := loaded.snapshot()
	got.Sheets = loaded.sheets
	after, _ := json.Marshal(got)
	if !bytes.Equal(original, after) {
		t.Fatal("migration changed records")
	}
	raw, e := os.ReadFile(filepath.Join(dir, "tecnolac.db"))
	if e != nil || !bytes.HasPrefix(raw, []byte("SQLite format 3")) {
		t.Fatal("not a SQLite database", e)
	}
	for _, table := range []string{"accounts", "movements", "products", "sheets"} {
		var count int
		if e = loaded.sql.QueryRow("SELECT count(*) FROM " + table).Scan(&count); e != nil || count == 0 {
			t.Fatal("missing SQL rows", table, e)
		}
	}
	if e = loaded.change(func(d *Database) error { d.Products[0].Notes = "Guardado en SQLite"; return nil }); e != nil {
		t.Fatal(e)
	}
	loaded.sql.Close()
	raw, _ = os.ReadFile(filepath.Join(dir, "cuentas.json"))
	if !bytes.Equal(raw, original) {
		t.Fatal("legacy overwritten")
	}
	os.Remove(filepath.Join(dir, "import-inicial.json"))
	again, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer again.sql.Close()
	if again.db.Products[0].Notes != "Guardado en SQLite" || len(again.sheets) != 1 {
		t.Fatal("loaded legacy instead of database")
	}
}
