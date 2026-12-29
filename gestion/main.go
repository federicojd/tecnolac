package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const loginUser = "tecnolac"
const developmentPassword = "tecnolac-dev"

//go:embed web/*
var assets embed.FS

type Session struct {
	CSRF    string
	Expires time.Time
}
type Attempt struct {
	Count int
	Until time.Time
}
type Server struct {
	store    *Store
	tmpl     *template.Template
	mu       sync.Mutex
	sessions map[string]Session
	attempts map[string]Attempt
}
type AccountRow struct {
	Account
	Balance int64
	Debt    int64
	Ready   bool
}
type LedgerRow struct {
	Movement
	Balance *int64
}
type Total struct {
	Kind, Currency string
	Debt, Favor    int64
	Count          int
}
type Page struct {
	FormulaRows                                                                                                 []FormulaComponentInput
	FormulaTotal                                                                                                string
	FormulaUnknown                                                                                              int
	FormulaComplete                                                                                             bool
	FormulaDemo                                                                                                 *FormulaDemo
	DocumentHistory                                                                                             []Document
	CertificateAlerts                                                                                           []CertificateAlert
	ExpiredCertificates, ExpiringCertificates                                                                   int
	Documents                                                                                                   []DocumentRow
	Document                                                                                                    Document
	Categories                                                                                                  []DocumentCategory
	DocumentCategory, DocumentState, DocumentDueFilter, DocumentDue, DocumentProductName                        string
	DocumentCount, ArchivedDocuments, PendingDocuments, DueDocuments                                            int
	DocumentMissing                                                                                             bool
	DeliveryRows                                                                                                []Delivery
	DeliveryRecord                                                                                              Delivery
	Clients                                                                                                     []Account
	DeliveryStockOptions                                                                                        []DeliveryStockOption
	ActiveDeliveries, DeliveryClientCount                                                                       int
	SelectedClient, DeliveryFilter, StockSelection                                                              string
	StockRows                                                                                                   []StockRow
	StockProducts                                                                                               []StockProduct
	StockLot                                                                                                    StockRow
	StockUnit, StockLotFilter, StockView, StockLotsURL, StockProductsURL                                        string
	StockProductCount, StockLotCount                                                                            int
	ProductionRows                                                                                              []Production
	ProductionRecord                                                                                            Production
	QuantityTotals                                                                                              []QuantityTotal
	SelectedProduct, DateFrom, DateTo, ProductionFilter, QuantityInput, ExportURL                               string
	ActiveProduction, VoidedProduction                                                                          int
	Products                                                                                                    []Product
	Product                                                                                                     Product
	Families                                                                                                    []ProductFamily
	ProductCount, ActiveProducts, DraftProducts, ArchivedProducts                                               int
	Family, ProductFilter, From                                                                                 string
	Page, Title, Subtitle, CSRF, Nonce, Error, Message, Kind, Query, Filter, Today, Submission                  string
	Accounts                                                                                                    []AccountRow
	Account                                                                                                     AccountRow
	Movements                                                                                                   []LedgerRow
	Totals                                                                                                      []Total
	Sheets                                                                                                      []Sheet
	Sheet                                                                                                       Sheet
	Audits                                                                                                      []Audit
	Sources                                                                                                     []Source
	SourceNotes                                                                                                 []string
	SourceCount, MovementCount, Pending, Reviewed, Differences, Manual, Empty, PageNo, Pages, Count, SheetIndex int
	Prev, Next                                                                                                  string
	CanEdit                                                                                                     bool
	Draft                                                                                                       url.Values
}

func funcs() template.FuncMap {
	return template.FuncMap{"appVersion": func() string { return buildVersion }, "environmentLabel": environmentLabel, "development": func() bool { return environment() == "development" }, "remote": func() bool { return os.Getenv("TECNOLAC_PUBLIC_URL") != "" }, "money": money, "date": func(s string) string {
		if d, e := time.Parse("2006-01-02", s); e == nil {
			return d.Format("02/01/2006")
		}
		return s
	}, "kind": func(k string) string {
		if k == "proveedor" {
			return "Proveedores"
		}
		return "Clientes"
	}, "kindone": func(k string) string {
		if k == "proveedor" {
			return "Proveedor"
		}
		return "Cliente"
	}, "equal": func(a, b int64) bool { return a == b }, "plus": func(a, b int) int { return a + b }, "timefmt": func(s string) string {
		d, e := time.Parse(time.RFC3339, s)
		if e != nil {
			return s
		}
		return d.Local().Format("02/01/2006 15:04")
	}, "movementLabel": movementLabel, "productStatus": productStatus, "triState": triState, "quantity": quantity, "stockToken": stockToken, "fileSize": fileSize, "categoryLabel": categoryLabel, "unitLabel": func(unit string) string {
		if unit == "unidad" {
			return "unidades"
		}
		return unit
	}}
}
func movementLabel(t string) string {
	switch t {
	case "cargo":
		return "Cargo / factura"
	case "pago":
		return "Cobro / pago"
	case "ajuste_deuda":
		return "Ajuste: aumenta deuda"
	case "ajuste_favor":
		return "Ajuste: reduce deuda"
	default:
		return "Importado de Excel"
	}
}
func newServer(s *Store) *Server {
	return &Server{store: s, tmpl: template.Must(template.New("layout").Funcs(funcs()).ParseFS(assets, "web/*.html")), sessions: map[string]Session{}, attempts: map[string]Attempt{}}
}
func (s *Server) render(w http.ResponseWriter, p Page, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if e := s.tmpl.ExecuteTemplate(w, "layout", p); e != nil {
		log.Print(e)
	}
}
func (s *Server) session(r *http.Request) (Session, bool) {
	c, e := r.Cookie("tecnolac_session")
	if e != nil {
		return Session{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.sessions[c.Value]
	if !ok || time.Now().After(v.Expires) {
		delete(s.sessions, c.Value)
		return Session{}, false
	}
	return v, true
}
func cookie(w http.ResponseWriter, r *http.Request, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: secureRequest(r), MaxAge: age})
}
func sameOrigin(r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" {
		u, e := url.Parse(o)
		return e == nil && u.Host == r.Host && (u.Scheme == "http" || u.Scheme == "https")
	}
	return true
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Tecnolac-App", "gestion")
	w.Header().Set("X-Tecnolac-Environment", environment())
	w.Header().Set("X-Tecnolac-Version", buildVersion)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	if r.URL.Path == "/favicon.ico" && r.Method == "GET" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.URL.Path == "/static/style.css" && r.Method == "GET" {
		b, _ := assets.ReadFile("web/style.css")
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write(b)
		return
	}
	if r.Method != "GET" && r.Method != "POST" {
		http.Error(w, "Método no permitido", 405)
		return
	}
	if r.Method == "POST" {
		if !sameOrigin(r) {
			http.Error(w, "Origen no autorizado", 403)
			return
		}
		if r.URL.Path == "/document-upload" {
			if _, ok := s.session(r); !ok {
				http.Redirect(w, r, "/login", 303)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, maxPDFSize+(1<<20))
			e := r.ParseMultipartForm(1 << 20)
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
			}
			if e != nil {
				http.Error(w, "No se pudo leer la carga. El PDF debe tener hasta 20 MB. Volvé atrás y seleccioná el archivo nuevamente.", 400)
				return
			}
		} else {
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			if e := r.ParseForm(); e != nil {
				http.Error(w, "Formulario inválido o demasiado grande", 400)
				return
			}
		}
	}
	if r.URL.Path == "/login" {
		s.login(w, r)
		return
	}
	sess, ok := s.session(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if r.Method == "POST" {
		if subtle.ConstantTimeCompare([]byte(r.PostForm.Get("csrf")), []byte(sess.CSRF)) != 1 {
			http.Error(w, "La sesión del formulario venció. Volvé a abrir la página.", 403)
			return
		}
		s.post(w, r, sess)
		return
	}
	if r.URL.Path == "/formula-demo" {
		s.formulaDemoPage(w, r, sess)
		return
	}
	d := s.store.snapshot()
	if validOption(r.URL.Path, "/documents", "/document-renew", "/document-new", "/document", "/document-file", "/documents-backup") {
		s.documentPage(w, r, sess, d)
		return
	}
	if validOption(r.URL.Path, "/deliveries", "/delivery-new", "/delivery-record", "/delivery-export") {
		s.deliveryPage(w, r, sess, d)
		return
	}

	if validOption(r.URL.Path, "/stock", "/stock-lot", "/stock-export") {
		s.stockPage(w, r, sess, d)
		return
	}

	if validOption(r.URL.Path, "/production", "/production-new", "/production-record", "/production-export") {
		s.productionPage(w, r, sess, d)
		return
	}

	if validOption(r.URL.Path, "/products", "/product", "/product-new", "/product-source") {
		s.productPage(w, r, sess, d)
		return
	}

	p := Page{Page: "dashboard", Title: "Un lugar para ver las cuentas", CSRF: sess.CSRF, Today: time.Now().Format("2006-01-02"), Submission: newID(), Message: r.URL.Query().Get("message"), Query: strings.TrimSpace(r.URL.Query().Get("q")), Filter: r.URL.Query().Get("filter")}
	p.Sources = d.Sources
	p.SourceNotes = d.Notes
	p.SourceCount = len(d.Accounts)
	p.MovementCount = len(d.Movements)
	totals := map[string]*Total{}
	for _, a := range d.Accounts {
		row := AccountRow{Account: a, Balance: balance(d, a), Ready: ready(a)}
		row.Debt = row.Balance * a.DebtSign
		if row.Ready {
			p.Reviewed++
			key := a.Kind + "/" + a.Currency
			if totals[key] == nil {
				totals[key] = &Total{Kind: a.Kind, Currency: a.Currency}
			}
			t := totals[key]
			t.Count++
			if row.Debt > 0 {
				t.Debt += row.Debt
			} else {
				t.Favor -= row.Debt
			}
		} else {
			p.Pending++
		}
		if a.DifferenceCount > 0 {
			p.Differences++
		}
		p.Accounts = append(p.Accounts, row)
	}
	for _, key := range []string{"cliente/ARS", "proveedor/ARS", "cliente/USD", "proveedor/USD"} {
		if t := totals[key]; t != nil {
			p.Totals = append(p.Totals, *t)
		}
	}
	switch r.URL.Path {
	case "/":
		p.CertificateAlerts, p.ExpiredCertificates, p.ExpiringCertificates = certificateAlerts(d.Documents, time.Now())
		p.Accounts = filterAccounts(p.Accounts, "", p.Query, "pending")
		if len(p.Accounts) > 8 {
			p.Accounts = p.Accounts[:8]
		}
	case "/accounts":
		p.Page = "accounts"
		p.Kind = r.URL.Query().Get("kind")
		if p.Kind != "cliente" && p.Kind != "proveedor" {
			p.Kind = "cliente"
		}
		p.Title = "Cuentas de clientes"
		if p.Kind == "proveedor" {
			p.Title = "Cuentas de proveedores"
		}
		p.Accounts = filterAccounts(p.Accounts, p.Kind, p.Query, p.Filter)
		p.Count = len(p.Accounts)
	case "/account":
		a := findAccount(&d, r.URL.Query().Get("id"))
		if a == nil {
			http.NotFound(w, r)
			return
		}
		p.Page = "account"
		p.Title = a.Name
		p.Kind = a.Kind
		p.Account = AccountRow{Account: *a, Balance: balance(d, *a), Ready: ready(*a)}
		p.Account.Debt = p.Account.Balance * a.DebtSign
		p.CanEdit = ready(*a)
		var rows []LedgerRow
		b := a.Computed
		if a.SourceBalance != nil {
			b = *a.SourceBalance
		}
		for _, m := range d.Movements {
			if m.AccountID != a.ID {
				continue
			}
			var bal *int64
			if m.Imported {
				bal = m.SourceBalance
			} else {
				if !m.Voided {
					b += a.Sign * (m.Credit - m.Debit)
				}
				n := b
				bal = &n
			}
			if p.Query != "" && !contains(m.Reference+" "+m.Invoice+" "+m.Concept+" "+m.Notes+" "+m.RawDate+" "+m.Date, p.Query) {
				continue
			}
			rows = append(rows, LedgerRow{m, bal})
		}
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
		p.Count = len(rows)
		p.PageNo, _ = strconv.Atoi(r.URL.Query().Get("page"))
		if p.PageNo < 1 {
			p.PageNo = 1
		}
		p.Pages = max(1, (len(rows)+59)/60)
		p.PageNo = min(p.PageNo, p.Pages)
		start := (p.PageNo - 1) * 60
		p.Movements = rows[start:min(start+60, len(rows))]
		base := "/account?id=" + url.QueryEscape(a.ID) + "&q=" + url.QueryEscape(p.Query) + "&page="
		if p.PageNo > 1 {
			p.Prev = base + strconv.Itoa(p.PageNo-1)
		}
		if p.PageNo < p.Pages {
			p.Next = base + strconv.Itoa(p.PageNo+1)
		}
	case "/import":
		p.Page = "import"
		p.Title = "Importación y revisión"
		p.Sheets = s.store.sheets
		for _, sh := range p.Sheets {
			if sh.Status == "revisión manual" {
				p.Manual++
			}
			if sh.Status == "vacía" {
				p.Empty++
			}
		}
	case "/sheet":
		index, e := strconv.Atoi(r.URL.Query().Get("index"))
		if e != nil || index < 0 || index >= len(s.store.sheets) {
			http.NotFound(w, r)
			return
		}
		p.Page = "sheet"
		p.Sheet = s.store.sheets[index]
		p.Title = p.Sheet.Name
		p.SheetIndex = index
		p.Count = len(p.Sheet.Raw)
		p.PageNo, _ = strconv.Atoi(r.URL.Query().Get("page"))
		if p.PageNo < 1 {
			p.PageNo = 1
		}
		p.Pages = max(1, (p.Count+99)/100)
		p.PageNo = min(p.PageNo, p.Pages)
		start := (p.PageNo - 1) * 100
		p.Sheet.Raw = p.Sheet.Raw[start:min(start+100, p.Count)]
		base := "/sheet?index=" + strconv.Itoa(index) + "&page="
		if p.PageNo > 1 {
			p.Prev = base + strconv.Itoa(p.PageNo-1)
		}
		if p.PageNo < p.Pages {
			p.Next = base + strconv.Itoa(p.PageNo+1)
		}
	case "/audit":
		p.Page = "audit"
		p.Title = "Actividad"
		for i := len(d.Audits) - 1; i >= max(0, len(d.Audits)-200); i-- {
			p.Audits = append(p.Audits, d.Audits[i])
		}
	case "/export":
		s.export(w, r, d)
		return
	case "/backup":
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="tecnolac-respaldo-`+time.Now().Format("2006-01-02")+`.json"`)
		_ = json.NewEncoder(w).Encode(d)
		return
	default:
		http.NotFound(w, r)
		return
	}
	s.render(w, p, 200)
}
func contains(s, q string) bool { return strings.Contains(strings.ToLower(s), strings.ToLower(q)) }
func filterAccounts(rows []AccountRow, kind, q, filter string) []AccountRow {
	out := []AccountRow{}
	for _, a := range rows {
		if kind != "" && a.Kind != kind {
			continue
		}
		if q != "" && !contains(a.Name+" "+a.SourceSheet+" "+a.Notes, q) {
			continue
		}
		if filter == "pending" && a.Ready {
			continue
		}
		if filter == "ready" && !a.Ready {
			continue
		}
		if filter == "debt" && (!a.Ready || a.Debt <= 0) {
			continue
		}
		if filter == "favor" && (!a.Ready || a.Debt >= 0) {
			continue
		}
		out = append(out, a)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.session(r); ok {
		http.Redirect(w, r, "/", 303)
		return
	}
	p := Page{Page: "login", Title: "Ingresar"}
	status := 200
	if r.Method == "POST" {
		c, e := r.Cookie("tecnolac_login")
		if e != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(r.PostForm.Get("nonce"))) != 1 || len(c.Value) != 32 {
			http.Error(w, "Volvé a abrir el inicio de sesión", 403)
			return
		}
		ip := clientIP(r)
		s.mu.Lock()
		attempt := s.attempts[ip]
		if time.Now().After(attempt.Until) {
			attempt = Attempt{Until: time.Now().Add(5 * time.Minute)}
		}
		attempt.Count++
		s.attempts[ip] = attempt
		s.mu.Unlock()
		if attempt.Count > 10 {
			p.Error = "Demasiados intentos. Volvé a intentar en cinco minutos."
			status = 429
		} else if loginPassword() != "" && subtle.ConstantTimeCompare([]byte(r.PostForm.Get("username")), []byte(loginUser)) == 1 && subtle.ConstantTimeCompare([]byte(r.PostForm.Get("password")), []byte(loginPassword())) == 1 {
			token := newID()
			s.mu.Lock()
			for k, v := range s.sessions {
				if time.Now().After(v.Expires) {
					delete(s.sessions, k)
				}
			}
			s.sessions[token] = Session{newID(), time.Now().Add(8 * time.Hour)}
			delete(s.attempts, ip)
			s.mu.Unlock()
			cookie(w, r, "tecnolac_session", token, 8*3600)
			cookie(w, r, "tecnolac_login", "", -1)
			http.Redirect(w, r, "/", 303)
			return
		} else {
			p.Error = "Usuario o contraseña incorrectos."
			status = 401
		}
	}
	p.Nonce = newID()
	if c, e := r.Cookie("tecnolac_login"); e == nil && len(c.Value) == 32 {
		p.Nonce = c.Value
	}
	cookie(w, r, "tecnolac_login", p.Nonce, 600)
	s.render(w, p, status)
}
func (s *Server) post(w http.ResponseWriter, r *http.Request, sess Session) {
	if r.URL.Path == "/document-upload" {
		s.uploadDocument(w, r, sess)
		return
	}
	if r.URL.Path == "/document-save" {
		s.saveDocument(w, r, sess)
		return
	}
	if r.URL.Path == "/document-archive" {
		s.archiveDocument(w, r, sess)
		return
	}
	if r.URL.Path == "/delivery-save" {
		s.saveDelivery(w, r, sess)
		return
	}
	if r.URL.Path == "/delivery-void" {
		s.voidDelivery(w, r, sess)
		return
	}
	if r.URL.Path == "/production-save" {
		s.saveProduction(w, r, sess)
		return
	}
	if r.URL.Path == "/production-void" {
		s.voidProduction(w, r, sess)
		return
	}
	if r.URL.Path == "/product-save" {
		s.saveProduct(w, r, sess)
		return
	}
	if r.URL.Path == "/logout" {
		if c, e := r.Cookie("tecnolac_session"); e == nil {
			s.mu.Lock()
			delete(s.sessions, c.Value)
			s.mu.Unlock()
		}
		cookie(w, r, "tecnolac_session", "", -1)
		http.Redirect(w, r, "/login", 303)
		return
	}
	var err error
	id := r.PostForm.Get("id")
	message := "Cambios guardados"
	switch r.URL.Path {
	case "/account-settings":
		err = s.store.change(func(d *Database) error {
			a := findAccount(d, id)
			if a == nil {
				return fmt.Errorf("Cuenta no encontrada")
			}
			rev, _ := strconv.Atoi(r.PostForm.Get("revision"))
			if a.Revision != rev {
				return fmt.Errorf("La cuenta cambió en otra pestaña. Recargá antes de editar")
			}
			currency := r.PostForm.Get("currency")
			debtSign, _ := strconv.ParseInt(r.PostForm.Get("debt_sign"), 10, 64)
			sign, _ := strconv.ParseInt(r.PostForm.Get("sign"), 10, 64)
			if (currency != "ARS" && currency != "USD") || (debtSign != 1 && debtSign != -1) || (sign != 1 && sign != -1) || r.PostForm.Get("confirm") != "yes" {
				return fmt.Errorf("Confirmá moneda, fórmula, sentido del saldo y revisión de la cuenta")
			}
			for _, m := range d.Movements {
				if m.AccountID == id && !m.Imported && (a.Sign != sign || a.DebtSign != debtSign || a.Currency != currency) {
					return fmt.Errorf("Esta cuenta ya tiene movimientos nuevos: su moneda y convención no se pueden cambiar")
				}
			}
			name := strings.TrimSpace(r.PostForm.Get("name"))
			notes := strings.TrimSpace(r.PostForm.Get("notes"))
			if name == "" || len(name) > 200 || len(notes) > 5000 {
				return fmt.Errorf("Revisá el nombre o las observaciones")
			}
			before := fmt.Sprintf("%s; %s; fórmula %d; signo deuda %d; revisión %t; notas: %s", a.Name, a.Currency, a.Sign, a.DebtSign, a.Reviewed, a.Notes)
			a.Name = name
			a.Currency = currency
			a.CurrencyConfirmed = true
			a.DebtSign = debtSign
			a.Sign = sign
			a.SignConfirmed = true
			a.Reviewed = true
			a.Notes = notes
			a.Revision++
			audit(d, "Cuenta revisada", id, before+" → "+fmt.Sprintf("%s; %s; fórmula %d; signo deuda %d; notas: %s", a.Name, currency, sign, debtSign, notes))
			return nil
		})
		message = "Cuenta revisada. Ya podés registrar movimientos."
	case "/movement":
		err = s.store.change(func(d *Database) error {
			a := findAccount(d, id)
			if a == nil {
				return fmt.Errorf("Cuenta no encontrada")
			}
			if !ready(*a) {
				return fmt.Errorf("Primero confirmá la moneda y el sentido del saldo")
			}
			submission := r.PostForm.Get("submission")
			if len(submission) != 32 {
				return fmt.Errorf("Formulario inválido")
			}
			for _, m := range d.Movements {
				if m.ID == submission {
					if m.AccountID == id {
						return nil
					}
					return fmt.Errorf("Identificador de movimiento en uso")
				}
			}
			rev, _ := strconv.Atoi(r.PostForm.Get("revision"))
			if rev != a.Revision {
				return fmt.Errorf("Los datos de la cuenta cambiaron. Volvé a abrir el formulario antes de registrar el movimiento")
			}
			amount, e := parseMoney(r.PostForm.Get("amount"))
			if e != nil {
				return e
			}
			date := r.PostForm.Get("date")
			day, e := time.Parse("2006-01-02", date)
			if e != nil || day.Year() < 2000 || day.After(time.Now().AddDate(1, 0, 0)) {
				return fmt.Errorf("Fecha inválida o fuera de rango")
			}
			typ := r.PostForm.Get("type")
			factor := int64(1)
			switch typ {
			case "cargo", "ajuste_deuda":
			case "pago", "ajuste_favor":
				factor = -1
			default:
				return fmt.Errorf("Tipo de movimiento inválido")
			}
			concept := strings.TrimSpace(r.PostForm.Get("concept"))
			if concept == "" || len(concept) > 1000 {
				return fmt.Errorf("Completá un concepto de hasta 1000 caracteres")
			}
			if strings.HasPrefix(typ, "ajuste") && len(strings.TrimSpace(r.PostForm.Get("notes"))) < 5 {
				return fmt.Errorf("Explicá el motivo del ajuste en observaciones")
			}
			for _, key := range []string{"invoice", "reference", "notes"} {
				if len(r.PostForm.Get(key)) > 5000 {
					return fmt.Errorf("El campo %s es demasiado largo", key)
				}
			}
			m := Movement{ID: submission, AccountID: id, Date: date, Reference: strings.TrimSpace(r.PostForm.Get("reference")), Invoice: strings.TrimSpace(r.PostForm.Get("invoice")), Concept: concept, Notes: strings.TrimSpace(r.PostForm.Get("notes")), Type: typ, CreatedAt: time.Now().Format(time.RFC3339), CreatedBy: loginUser}
			delta := a.DebtSign * factor * amount
			if delta*a.Sign > 0 {
				m.Credit = amount
			} else {
				m.Debit = amount
			}
			d.Movements = append(d.Movements, m)
			a.LastDate = max(a.LastDate, date)
			audit(d, "Movimiento registrado", id, submission+" · "+movementLabel(typ)+" · "+a.Currency+" "+money(amount)+" · "+concept)
			return nil
		})
		message = "Movimiento registrado"
	case "/new-account":
		id = r.PostForm.Get("submission")
		err = s.store.change(func(d *Database) error {
			if len(id) != 32 {
				return fmt.Errorf("Formulario de creación inválido")
			}
			if findAccount(d, id) != nil {
				return nil
			}
			name := strings.TrimSpace(r.PostForm.Get("name"))
			kind := r.PostForm.Get("kind")
			currency := r.PostForm.Get("currency")
			if name == "" || len(name) > 200 || (kind != "cliente" && kind != "proveedor") || (currency != "ARS" && currency != "USD") {
				return fmt.Errorf("Revisá nombre, tipo y moneda")
			}
			zero := int64(0)
			a := Account{ID: id, Name: name, Kind: kind, Currency: currency, CurrencyConfirmed: true, Sign: 1, SignConfirmed: true, DebtSign: -1, Reviewed: true, SourceBalance: &zero, Revision: 1, Notes: strings.TrimSpace(r.PostForm.Get("notes"))}
			if len(a.Notes) > 5000 {
				return fmt.Errorf("Las observaciones son demasiado largas")
			}
			d.Accounts = append(d.Accounts, a)
			audit(d, "Cuenta creada", id, name+" · "+currency+" · apertura cero")
			return nil
		})
		message = "Cuenta creada con saldo cero"
	case "/void":
		mid := r.PostForm.Get("movement_id")
		reason := strings.TrimSpace(r.PostForm.Get("reason"))
		err = s.store.change(func(d *Database) error {
			if len(reason) < 5 || len(reason) > 1000 {
				return fmt.Errorf("Indicá un motivo de anulación de 5 a 1000 caracteres")
			}
			for i := range d.Movements {
				m := &d.Movements[i]
				if m.ID == mid && m.AccountID == id {
					if m.Imported {
						return fmt.Errorf("Los movimientos importados se conservan intactos; registrá un ajuste con su motivo")
					}
					if m.Voided {
						return nil
					}
					m.Voided = true
					m.VoidReason = reason
					m.VoidedAt = time.Now().Format(time.RFC3339)
					audit(d, "Movimiento anulado", id, mid+" · "+reason)
					return nil
				}
			}
			return fmt.Errorf("Movimiento no encontrado")
		})
		message = "Movimiento anulado; se conserva en el historial"
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		status := 400
		if strings.Contains(err.Error(), "no se pudo") || strings.Contains(err.Error(), "permission denied") {
			status = 500
		}
		s.render(w, Page{Page: "error", Title: "No se guardaron cambios", Error: err.Error(), CSRF: sess.CSRF, Draft: r.PostForm}, status)
		return
	}
	http.Redirect(w, r, "/account?id="+url.QueryEscape(id)+"&message="+url.QueryEscape(message), 303)
}
func csvSafe(s string) string {
	if len(s) > 0 && strings.ContainsAny(s[:1], "=+-@\t\r\n") {
		return "'" + s
	}
	return s
}
func (s *Server) export(w http.ResponseWriter, r *http.Request, d Database) {
	a := findAccount(&d, r.URL.Query().Get("id"))
	if a == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="cuenta-`+a.ID+`.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	c := csv.NewWriter(w)
	c.Comma = ';'
	_ = c.Write([]string{"Cuenta", "Moneda", "Moneda confirmada", "Fecha", "Fecha original", "Concepto", "Remito / referencia", "Factura", "Crédito", "Débito", "Saldo guardado Excel", "Origen", "Fila", "Anulado", "Observaciones", "Advertencias"})
	for _, m := range d.Movements {
		if m.AccountID != a.ID {
			continue
		}
		b := ""
		if m.SourceBalance != nil {
			b = money(*m.SourceBalance)
		}
		origin := "App"
		if m.Imported {
			origin = a.SourceFile + " / " + a.SourceSheet + " / " + a.SourceRange
		}
		row := []string{a.Name, a.Currency, strconv.FormatBool(a.CurrencyConfirmed), m.Date, m.RawDate, m.Concept, m.Reference, m.Invoice, money(m.Credit), money(m.Debit), b, origin, strconv.Itoa(m.SourceRow), strconv.FormatBool(m.Voided), m.Notes + " " + m.VoidReason, strings.Join(m.Warnings, "; ")}
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		_ = c.Write(row)
	}
	c.Flush()
}
func main() {
	dir := flag.String("data", defaultDataDir(), "Carpeta de datos")
	port := flag.Int("port", 8092, "Puerto local")
	flag.Parse()
	abs, e := filepath.Abs(*dir)
	if e != nil {
		log.Fatal(e)
	}
	if e = validateEnvironment(abs); e != nil {
		log.Fatal(e)
	}
	if e = os.MkdirAll(abs, 0700); e != nil {
		log.Fatal(e)
	}
	lockPath := filepath.Join(abs, ".gestion.lock")
	lock, e := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		log.Fatal(e)
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		log.Fatal("Ya hay otra instancia usando esta carpeta de datos: ", e)
	}

	store, e := openStore(abs)
	if e != nil {
		log.Fatal(e)
	}

	defer store.sql.Close()

	server := &http.Server{Addr: fmt.Sprintf("127.0.0.1:%d", *port), Handler: newServer(store), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second}
	log.Printf("Tecnolac Gestión: http://%s — datos: %s", server.Addr, abs)
	shutdownCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		<-shutdownCtx.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Print("Cierre del servidor: ", err)
			_ = server.Close()
		}
		close(shutdownDone)
	}()
	if e = server.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
	<-shutdownDone
}

// Only the local reverse proxy may supply client and HTTPS headers.
func trustedProxy(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return os.Getenv("TECNOLAC_PUBLIC_URL") != "" && err == nil && ip != nil && ip.IsLoopback()
}
func secureRequest(r *http.Request) bool {
	return r.TLS != nil || trustedProxy(r) && r.Header.Get("X-Forwarded-Proto") == "https"
}
func clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if trustedProxy(r) {
		if ip := net.ParseIP(r.Header.Get("X-Real-IP")); ip != nil {
			return ip.String()
		}
	}
	return host
}
