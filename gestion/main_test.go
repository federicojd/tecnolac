package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	n := int64(-10000)
	d := Database{Version: 1, Accounts: []Account{{ID: "customer", Name: "Cliente de prueba", Kind: "cliente", Currency: "ARS", Sign: 1, SourceBalance: &n, Revision: 1}}, Movements: []Movement{{ID: "original", AccountID: "customer", Imported: true, Debit: 10000, SourceBalance: &n, SourceRow: 7, Date: "2026-12-20"}}}
	b, _ := json.Marshal(d)
	os.WriteFile(filepath.Join(dir, "import-inicial.json"), b, 0600)
	store, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	s := newServer(store)
	s.sessions["valid-session"] = Session{"valid-csrf", time.Now().Add(time.Hour)}
	return s, dir
}
func req(s *Server, method, target string, v url.Values, auth bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if auth {
		r.AddCookie(&http.Cookie{Name: "tecnolac_session", Value: "valid-session"})
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func settings() url.Values {
	return url.Values{"csrf": {"valid-csrf"}, "id": {"customer"}, "revision": {"1"}, "currency": {"ARS"}, "sign": {"1"}, "debt_sign": {"-1"}, "confirm": {"yes"}, "name": {"Cliente de prueba"}}
}
func move(id, typ, amount string) url.Values {
	return url.Values{"csrf": {"valid-csrf"}, "id": {"customer"}, "revision": {"2"}, "submission": {id}, "date": {"2026-12-28"}, "type": {typ}, "amount": {amount}, "concept": {"Prueba de operación"}}
}
func TestMoneyExact(t *testing.T) {
	for input, want := range map[string]int64{"0,01": 1, "1.234,56": 123456, "1234.56": 123456, "5000": 500000, "1,5": 150, "999.999.999,99": 99999999999} {
		got, e := parseMoney(input)
		if e != nil || got != want {
			t.Fatalf("%s = %d %v", input, got, e)
		}
	}
	for _, s := range []string{"0", "-1", "NaN", "1e6", "1,234", "1.23,00", "1..000,00", "1.234.56", "1,", "99999999999999999"} {
		if _, e := parseMoney(s); e == nil {
			t.Fatalf("invalid amount accepted: %s", s)
		}
	}
	if money(-123456) != "−1.234,56" {
		t.Fatal(money(-123456))
	}
}
func TestAuthenticationAndCSRF(t *testing.T) {
	s, _ := testServer(t)
	for _, path := range []string{"/", "/accounts", "/account?id=customer", "/export?id=customer", "/backup", "/import", "/audit"} {
		w := req(s, "GET", path, nil, false)
		if w.Code != 303 {
			t.Fatalf("%s accessible: %d", path, w.Code)
		}
	}
	w := req(s, "POST", "/movement", url.Values{"id": {"customer"}}, true)
	if w.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	r := httptest.NewRequest("POST", "/account-settings", strings.NewReader(settings().Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://other.example")
	r.AddCookie(&http.Cookie{Name: "tecnolac_session", Value: "valid-session"})
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross-origin accepted")
	}
}
func TestLoginLogout(t *testing.T) {
	s, _ := testServer(t)
	w := req(s, "GET", "/login", nil, false)
	var nonce *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "tecnolac_login" {
			nonce = c
		}
	}
	if nonce == nil {
		t.Fatal("no login nonce")
	}
	r := httptest.NewRequest("POST", "/login", strings.NewReader(url.Values{"nonce": {nonce.Value}, "username": {loginUser}, "password": {loginPassword()}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(nonce)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	var cookie *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == "tecnolac_session" {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("invalid session cookie")
	}
	r = httptest.NewRequest("GET", "/", nil)
	r.AddCookie(cookie)
	session, ok := s.session(r)
	if !ok {
		t.Fatal("login failed")
	}
	r = httptest.NewRequest("POST", "/logout", strings.NewReader(url.Values{"csrf": {session.CSRF}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(cookie)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	r = httptest.NewRequest("GET", "/", nil)
	r.AddCookie(cookie)
	if _, ok = s.session(r); ok {
		t.Fatal("logout failed")
	}
}
func TestLedgerPersistenceIdempotenceAndVoid(t *testing.T) {
	s, dir := testServer(t)
	v := move(strings.Repeat("a", 32), "cargo", "50,25")
	if w := req(s, "POST", "/movement", v, true); w.Code != 400 {
		t.Fatal("unreviewed account writable")
	}
	if w := req(s, "POST", "/account-settings", settings(), true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	for i := 0; i < 2; i++ {
		if w := req(s, "POST", "/movement", v, true); w.Code != 303 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	d := s.store.snapshot()
	if len(d.Movements) != 2 || balance(d, d.Accounts[0]) != -15025 {
		t.Fatal("incorrect balance or duplicate", len(d.Movements), balance(d, d.Accounts[0]))
	}
	v = move(strings.Repeat("b", 32), "pago", "25,25")
	if w := req(s, "POST", "/movement", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d = s.store.snapshot()
	if balance(d, d.Accounts[0]) != -12500 {
		t.Fatal("payment did not reduce debt")
	}
	v = url.Values{"csrf": {"valid-csrf"}, "id": {"customer"}, "movement_id": {strings.Repeat("a", 32)}, "reason": {"Error de carga"}}
	if w := req(s, "POST", "/void", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d = s.store.snapshot()
	if balance(d, d.Accounts[0]) != -7475 {
		t.Fatal("void incorrect")
	}
	v.Set("movement_id", "original")
	if w := req(s, "POST", "/void", v, true); w.Code != 400 {
		t.Fatal("imported row changed")
	}
	loaded, e := openStore(dir)
	if e != nil || len(loaded.db.Movements) != 3 || balance(loaded.db, loaded.db.Accounts[0]) != -7475 {
		t.Fatal("restart lost state", e)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "backups", "*.json"))
	if len(files) == 0 {
		t.Fatal("missing backups")
	}
	if len(d.Audits) != 4 {
		t.Fatal("incorrect audit trail", len(d.Audits))
	}
}
func TestConventionsAndCurrencyLock(t *testing.T) {
	for _, sign := range []string{"1", "-1"} {
		for _, debt := range []string{"1", "-1"} {
			s, _ := testServer(t)
			v := settings()
			v.Set("sign", sign)
			v.Set("debt_sign", debt)
			req(s, "POST", "/account-settings", v, true)
			d := s.store.snapshot()
			before := balance(d, d.Accounts[0]) * d.Accounts[0].DebtSign
			w := req(s, "POST", "/movement", move(strings.Repeat("c", 32), "cargo", "10"), true)
			if w.Code != 303 {
				t.Fatal(w.Body.String())
			}
			d = s.store.snapshot()
			after := balance(d, d.Accounts[0]) * d.Accounts[0].DebtSign
			if after-before != 1000 {
				t.Fatal("wrong direction", sign, debt)
			}
			v.Set("revision", "2")
			v.Set("currency", "USD")
			if w = req(s, "POST", "/account-settings", v, true); w.Code != 400 {
				t.Fatal("currency changed after movements")
			}
		}
	}
}
func TestStaleSettingsAndMovement(t *testing.T) {
	s, _ := testServer(t)
	if w := req(s, "POST", "/account-settings", settings(), true); w.Code != 303 {
		t.Fatal(w.Code)
	}
	if w := req(s, "POST", "/account-settings", settings(), true); w.Code != 400 {
		t.Fatal("stale metadata accepted")
	}
	v := move(strings.Repeat("d", 32), "cargo", "10")
	v.Set("revision", "1")
	if w := req(s, "POST", "/movement", v, true); w.Code != 400 {
		t.Fatal("stale movement form accepted")
	}
}
func TestRenderRoutesAndEscaping(t *testing.T) {
	s, _ := testServer(t)
	s.store.db.Accounts[0].Name = "<script>alert(1)</script>"
	for _, path := range []string{"/", "/accounts?kind=cliente", "/account?id=customer", "/import", "/audit", "/backup", "/export?id=customer"} {
		w := req(s, "GET", path, nil, true)
		if w.Code != 200 {
			t.Fatal(path, w.Code, w.Body.String())
		}
		if path != "/backup" && path != "/export?id=customer" && strings.Contains(w.Body.String(), "<script>") {
			t.Fatal("unescaped input")
		}
	}
	req(s, "POST", "/account-settings", settings(), true)
	req(s, "POST", "/movement", move(strings.Repeat("e", 32), "pago", "10"), true)
	w := req(s, "GET", "/account?id=customer", nil, true)
	if !strings.Contains(w.Body.String(), `name="csrf" value="valid-csrf"`) {
		t.Fatal("missing CSRF in void form")
	}
	if csvSafe("=1+1") != "'=1+1" {
		t.Fatal("CSV formula unsafe")
	}
}
func TestFailureLeavesStoreUnchanged(t *testing.T) {
	s, dir := testServer(t)
	os.WriteFile(filepath.Join(dir, "backups"), []byte("not a folder"), 0600)
	w := req(s, "POST", "/account-settings", settings(), true)
	if w.Code == 303 || s.store.db.Accounts[0].Reviewed {
		t.Fatal("failed write committed to memory")
	}
}
func TestSeedIntegrity(t *testing.T) {
	b, e := os.ReadFile("data/import-inicial.json")
	if e != nil {
		t.Fatal(e)
	}
	var d Database
	if e = json.Unmarshal(b, &d); e != nil {
		t.Fatal(e)
	}
	s := &Store{sheets: d.Sheets}
	if len(d.Accounts) != 100 || len(d.Movements) != 10985 || len(s.sheets) != 90 {
		t.Fatal("unexpected import dimensions")
	}
	seen := map[string]bool{}
	for _, a := range d.Accounts {
		if seen[a.ID] {
			t.Fatal("duplicate account")
		}
		seen[a.ID] = true
		if ready(a) {
			t.Fatal("import silently approved")
		}
	}
	mids := map[string]bool{}
	for _, m := range d.Movements {
		if !seen[m.AccountID] || mids[m.ID] {
			t.Fatal("orphan or duplicate movement")
		}
		mids[m.ID] = true
	}
	for _, sh := range s.sheets {
		if sh.Status == "revisión manual" && len(sh.Raw) == 0 {
			t.Fatal("manual sheet lost")
		}
	}
}

func TestLoginMultipleTabsAndFavicon(t *testing.T) {
	s, _ := testServer(t)
	w := req(s, "GET", "/login", nil, false)
	var c *http.Cookie
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "tecnolac_login" {
			c = cookie
		}
	}
	r := httptest.NewRequest("GET", "/login", nil)
	r.AddCookie(c)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `name="nonce" value="`+c.Value+`"`) {
		t.Fatal("opening another login page invalidates form")
	}
	if w = req(s, "GET", "/favicon.ico", nil, false); w.Code != 204 || len(w.Result().Cookies()) != 0 {
		t.Fatal("favicon changes login state")
	}
}

func TestNewAccountSubmissionIsIdempotent(t *testing.T) {
	s, _ := testServer(t)
	v := url.Values{"csrf": {"valid-csrf"}, "submission": {strings.Repeat("f", 32)}, "name": {"Nueva"}, "kind": {"proveedor"}, "currency": {"USD"}}
	for i := 0; i < 2; i++ {
		if w := req(s, "POST", "/new-account", v, true); w.Code != 303 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	d := s.store.snapshot()
	if len(d.Accounts) != 2 {
		t.Fatal("duplicate account creation")
	}
	a := findAccount(&d, strings.Repeat("f", 32))
	if a == nil || balance(d, *a) != 0 || !ready(*a) {
		t.Fatal("invalid new account")
	}
}
