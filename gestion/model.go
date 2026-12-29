package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Account struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Kind              string   `json:"kind"`
	SourceFile        string   `json:"source_file"`
	SourceSheet       string   `json:"source_sheet"`
	SourceRange       string   `json:"source_range"`
	Currency          string   `json:"currency"`
	CurrencyConfirmed bool     `json:"currency_confirmed"`
	Reviewed          bool     `json:"reviewed"`
	Sign              int64    `json:"sign"`
	SignConfirmed     bool     `json:"sign_confirmed"`
	DebtSign          int64    `json:"debt_sign"`
	Notes             string   `json:"notes"`
	HeaderNotes       []string `json:"header_notes"`
	Warnings          []string `json:"warnings"`
	Opening           int64    `json:"opening_cents"`
	SourceBalance     *int64   `json:"source_balance_cents"`
	Computed          int64    `json:"computed_cents"`
	LastDate          string   `json:"last_date"`
	ImportedMovements int      `json:"imported_movements"`
	DifferenceCount   int      `json:"difference_count"`
	Revision          int      `json:"revision"`
}
type Movement struct {
	ID            string   `json:"id"`
	AccountID     string   `json:"account_id"`
	Date          string   `json:"date"`
	RawDate       string   `json:"raw_date"`
	Reference     string   `json:"reference"`
	Invoice       string   `json:"invoice"`
	Concept       string   `json:"concept"`
	Credit        int64    `json:"credit_cents"`
	Debit         int64    `json:"debit_cents"`
	SourceBalance *int64   `json:"source_balance_cents"`
	Notes         string   `json:"notes"`
	SourceRow     int      `json:"source_row"`
	Imported      bool     `json:"imported"`
	Warnings      []string `json:"warnings"`
	CreatedAt     string   `json:"created_at"`
	CreatedBy     string   `json:"created_by"`
	Type          string   `json:"type"`
	Voided        bool     `json:"voided"`
	VoidReason    string   `json:"void_reason"`
	VoidedAt      string   `json:"voided_at"`
}
type Source struct {
	Name       string `json:"name"`
	SHA        string `json:"sha256"`
	SheetCount int    `json:"sheet_count"`
}
type Cell struct {
	Cell  string `json:"cell"`
	Value string `json:"value"`
	Type  int    `json:"type"`
}
type RawRow struct {
	Row   int    `json:"row"`
	Cells []Cell `json:"cells"`
}
type Sheet struct {
	File       string   `json:"file"`
	Name       string   `json:"name"`
	Kind       string   `json:"kind"`
	Rows       int      `json:"rows"`
	Columns    int      `json:"columns"`
	Status     string   `json:"status"`
	Raw        []RawRow `json:"raw"`
	AccountIDs []string `json:"account_ids"`
}
type Audit struct {
	BeforeDocument                                                                       *Document   `json:",omitempty"`
	AfterDocument                                                                        *Document   `json:",omitempty"`
	BeforeDelivery                                                                       *Delivery   `json:",omitempty"`
	AfterDelivery                                                                        *Delivery   `json:",omitempty"`
	BeforeProduction                                                                     *Production `json:",omitempty"`
	AfterProduction                                                                      *Production `json:",omitempty"`
	At, User, Action, AccountID, ProductID, ProductionID, DeliveryID, DocumentID, Detail string
	BeforeProduct                                                                        *Product `json:",omitempty"`
	AfterProduct                                                                         *Product `json:",omitempty"`
}
type Database struct {
	Documents       []Document   `json:"documents"`
	DocumentsSeeded bool         `json:"documents_seeded"`
	Deliveries      []Delivery   `json:"deliveries"`
	Production      []Production `json:"production"`
	Products        []Product    `json:"products"`
	ProductsSeeded  bool         `json:"products_seeded"`
	Version         int          `json:"version"`
	Accounts        []Account    `json:"accounts"`
	Movements       []Movement   `json:"movements"`
	Sources         []Source     `json:"sources"`
	Sheets          []Sheet      `json:"sheets,omitempty"`
	ImportedAt      string       `json:"imported_at"`
	Notes           []string     `json:"notes"`
	Audits          []Audit      `json:"audits"`
}
type Store struct {
	sql    *sql.DB
	mu     sync.RWMutex
	db     Database
	sheets []Sheet
	dir    string
}

func newID() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}
func openStore(dir string) (*Store, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	s := &Store{dir: dir}
	loaded, e := s.openSQLite()
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			s.sql.Close()
		}
	}()
	if !loaded {
		if environment() == "production" {
			return nil, errors.New("producción requiere una base SQLite inicializada; no se importan JSON automáticamente")
		}
		b, e := os.ReadFile(filepath.Join(dir, "import-inicial.json"))
		if e != nil {
			return nil, e
		}
		var seed Database
		if e = json.Unmarshal(b, &seed); e != nil {
			return nil, e
		}
		s.sheets = seed.Sheets
		seed.Sheets = nil
		s.db = seed
		b, e = os.ReadFile(filepath.Join(dir, "cuentas.json"))
		if e == nil {
			if e = json.Unmarshal(b, &s.db); e != nil {
				return nil, fmt.Errorf("datos guardados inválidos; no se reemplazaron: %w", e)
			}
		} else if !os.IsNotExist(e) {
			return nil, e
		}
	}
	if s.db.Version != 1 {
		return nil, errors.New("versión de datos no compatible")
	}
	if environment() == "production" {
		ok = true
		return s, nil
	}
	before := s.snapshot()
	if e = seedProducts(&s.db); e != nil {
		return nil, e
	}
	if e = seedDocuments(s); e != nil {
		return nil, e
	}
	if !loaded {
		migration := s.snapshot()
		migration.Sheets = s.sheets
		b, e := json.Marshal(migration)
		if e != nil {
			return nil, e
		}
		if e = atomicFile(filepath.Join(dir, "respaldo-antes-sqlite.json"), b); e != nil {
			return nil, e
		}
		before = Database{}
	}
	if e = s.persistSQLite(before, s.db, !loaded); e != nil {
		return nil, e
	}
	ok = true
	return s, nil
}
func (s *Store) snapshot() Database {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, _ := json.Marshal(s.db)
	var d Database
	_ = json.Unmarshal(b, &d)
	return d
}
func (s *Store) change(fn func(*Database) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, e := json.Marshal(s.db)
	if e != nil {
		return e
	}
	var next Database
	if e = json.Unmarshal(b, &next); e != nil {
		return e
	}
	if e = fn(&next); e != nil {
		return e
	}
	next.Sheets = nil
	if e = os.MkdirAll(s.dir, 0700); e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Join(s.dir, "backups"), 0700); e != nil {
		return e
	}
	backup := filepath.Join(s.dir, "backups", time.Now().UTC().Format("20060102-150405.000000000")+".json")
	if e = atomicFile(backup, b); e != nil {
		return fmt.Errorf("no se pudo guardar respaldo: %w", e)
	}
	if e = s.persistSQLite(s.db, next, false); e != nil {
		return e
	}
	s.db = next
	files, _ := filepath.Glob(filepath.Join(s.dir, "backups", "*.json"))
	sort.Strings(files)
	if len(files) > 20 {
		for _, p := range files[:len(files)-20] {
			_ = os.Remove(p)
		}
	}
	return nil
}
func atomicFile(p string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(p), ".tecnolac-*.tmp")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	return os.Rename(name, p)
}
func findAccount(d *Database, id string) *Account {
	for i := range d.Accounts {
		if d.Accounts[i].ID == id {
			return &d.Accounts[i]
		}
	}
	return nil
}
func balance(d Database, a Account) int64 {
	b := a.Computed
	if a.SourceBalance != nil {
		b = *a.SourceBalance
	}
	for _, m := range d.Movements {
		if m.AccountID == a.ID && !m.Imported && !m.Voided {
			b += a.Sign * (m.Credit - m.Debit)
		}
	}
	return b
}
func ready(a Account) bool {
	return a.Reviewed && a.CurrencyConfirmed && a.SignConfirmed && (a.Sign == 1 || a.Sign == -1) && (a.DebtSign == 1 || a.DebtSign == -1) && (a.Currency == "ARS" || a.Currency == "USD")
}
func money(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := strconv.FormatInt(n/100, 10)
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	v := fmt.Sprintf("%s,%02d", digits, n%100)
	if neg {
		return "−" + v
	}
	return v
}
func parseMoney(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("Ingresá un importe mayor que cero")
	}
	if strings.Contains(s, ",") {
		parts := strings.Split(s, ",")
		if len(parts) != 2 || len(parts[1]) > 2 || len(parts[1]) == 0 {
			return 0, errors.New("Usá hasta dos decimales, por ejemplo 1.234,56")
		}
		groups := strings.Split(parts[0], ".")
		if len(groups) > 1 {
			if len(groups[0]) < 1 || len(groups[0]) > 3 {
				return 0, errors.New("Separadores de miles inválidos")
			}
			for _, g := range groups[1:] {
				if len(g) != 3 {
					return 0, errors.New("Separadores de miles inválidos")
				}
			}
		}
		s = strings.ReplaceAll(parts[0], ".", "") + "." + parts[1]
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 || len(parts[0]) == 0 {
		return 0, errors.New("Importe inválido")
	}
	dec := "00"
	if len(parts) == 2 {
		if len(parts[1]) < 1 || len(parts[1]) > 2 {
			return 0, errors.New("Usá hasta dos decimales")
		}
		dec = parts[1]
		if len(dec) == 1 {
			dec += "0"
		}
	}
	digits := parts[0] + dec
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, errors.New("Ingresá solo números y separadores, sin signo ni símbolo de moneda")
		}
	}
	n, e := strconv.ParseInt(digits, 10, 64)
	if e != nil || n <= 0 || n > 99999999999999 {
		return 0, errors.New("Importe fuera de rango")
	}
	return n, nil
}
func audit(d *Database, action, id, detail string) {
	d.Audits = append(d.Audits, Audit{At: time.Now().Format(time.RFC3339), User: loginUser, Action: action, AccountID: id, Detail: detail})
}
