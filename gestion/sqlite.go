package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	_ "modernc.org/sqlite"
)

var entityTables = []string{"accounts", "movements", "products", "production", "deliveries", "documents", "audits", "sources", "sheets"}

func (s *Store) openSQLite() (bool, error) {
	dbPath := filepath.Join(s.dir, "tecnolac.db")
	// Create with private permissions before SQLite opens it (including first migration).
	f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false, err
	}
	f.Close()
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return false, err
	}
	db.SetMaxOpenConns(1)
	s.sql = db
	fail := func(e error) (bool, error) { db.Close(); return false, e }
	for _, q := range []string{"PRAGMA busy_timeout=5000", "PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL", "CREATE TABLE IF NOT EXISTS metadata (id INTEGER PRIMARY KEY CHECK(id=1), payload TEXT NOT NULL CHECK(json_valid(payload)))"} {
		if _, err = db.Exec(q); err != nil {
			return fail(err)
		}
	}
	for _, table := range entityTables {
		if _, err = db.Exec("CREATE TABLE IF NOT EXISTS " + table + " (id TEXT PRIMARY KEY, position INTEGER NOT NULL, payload TEXT NOT NULL CHECK(json_valid(payload)))"); err != nil {
			return fail(err)
		}
	}
	var meta []byte
	err = db.QueryRow("SELECT payload FROM metadata WHERE id=1").Scan(&meta)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return fail(err)
	}
	if err = json.Unmarshal(meta, &s.db); err != nil {
		return fail(err)
	}
	for _, table := range entityTables {
		rows, e := db.Query("SELECT payload FROM " + table + " ORDER BY position")
		if e != nil {
			return fail(e)
		}
		var raw []json.RawMessage
		for rows.Next() {
			var b []byte
			if e = rows.Scan(&b); e != nil {
				break
			}
			raw = append(raw, json.RawMessage(b))
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		if e != nil {
			return fail(e)
		}
		b, e := json.Marshal(raw)
		if e != nil {
			return fail(e)
		}
		targets := map[string]any{"accounts": &s.db.Accounts, "movements": &s.db.Movements, "products": &s.db.Products, "production": &s.db.Production, "deliveries": &s.db.Deliveries, "documents": &s.db.Documents, "audits": &s.db.Audits, "sources": &s.db.Sources, "sheets": &s.sheets}
		if e = json.Unmarshal(b, targets[table]); e != nil {
			return fail(e)
		}
	}
	return true, nil
}

// Each entity is an independent SQL row; only changed rows are written.
func syncRows[T any](tx *sql.Tx, table string, before, after []T, key func(T, int) string) error {
	old := map[string]string{}
	positions := map[string]int{}
	for i, v := range before {
		b, e := json.Marshal(v)
		if e != nil {
			return e
		}
		old[key(v, i)] = string(b)
		positions[key(v, i)] = i
	}
	stmt, e := tx.Prepare("INSERT INTO " + table + " (id,position,payload) VALUES (?,?,?) ON CONFLICT(id) DO UPDATE SET position=excluded.position,payload=excluded.payload")
	if e != nil {
		return e
	}
	defer stmt.Close()
	seen := map[string]bool{}
	for i, v := range after {
		id := key(v, i)
		if id == "" || seen[id] {
			return fmt.Errorf("identificador duplicado o vacío en %s", table)
		}
		seen[id] = true
		b, e := json.Marshal(v)
		if e != nil {
			return e
		}
		if old[id] != string(b) || positions[id] != i {
			if _, e = stmt.Exec(id, i, string(b)); e != nil {
				return e
			}
		}
	}
	for id := range old {
		if !seen[id] {
			if _, e = tx.Exec("DELETE FROM "+table+" WHERE id=?", id); e != nil {
				return e
			}
		}
	}
	return nil
}
func (s *Store) persistSQLite(before, next Database, initial bool) error {
	tx, e := s.sql.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	jobs := []func() error{
		func() error {
			return syncRows(tx, "accounts", before.Accounts, next.Accounts, func(v Account, _ int) string { return v.ID })
		},
		func() error {
			return syncRows(tx, "movements", before.Movements, next.Movements, func(v Movement, _ int) string { return v.ID })
		},
		func() error {
			return syncRows(tx, "products", before.Products, next.Products, func(v Product, _ int) string { return v.ID })
		},
		func() error {
			return syncRows(tx, "production", before.Production, next.Production, func(v Production, _ int) string { return v.ID })
		},
		func() error {
			return syncRows(tx, "deliveries", before.Deliveries, next.Deliveries, func(v Delivery, _ int) string { return v.ID })
		},
		func() error {
			return syncRows(tx, "documents", before.Documents, next.Documents, func(v Document, _ int) string { return v.ID })
		},
		func() error {
			return syncRows(tx, "audits", before.Audits, next.Audits, func(_ Audit, i int) string { return strconv.Itoa(i) })
		},
		func() error {
			return syncRows(tx, "sources", before.Sources, next.Sources, func(_ Source, i int) string { return strconv.Itoa(i) })
		},
	}
	for _, job := range jobs {
		if e = job(); e != nil {
			return e
		}
	}
	if initial {
		if e = syncRows(tx, "sheets", nil, s.sheets, func(_ Sheet, i int) string { return strconv.Itoa(i) }); e != nil {
			return e
		}
	}
	meta := next
	meta.Accounts = nil
	meta.Movements = nil
	meta.Products = nil
	meta.Production = nil
	meta.Deliveries = nil
	meta.Documents = nil
	meta.Audits = nil
	meta.Sources = nil
	meta.Sheets = nil
	b, e := json.Marshal(meta)
	if e != nil {
		return e
	}
	if _, e = tx.Exec("INSERT INTO metadata(id,payload) VALUES(1,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload WHERE metadata.payload<>excluded.payload", string(b)); e != nil {
		return e
	}
	return tx.Commit()
}
