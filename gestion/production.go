package main

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Production struct {
	ID            string `json:"id"`
	ProductID     string `json:"product_id"`
	ProductName   string `json:"product_name"`
	ProductCode   string `json:"product_code"`
	ProductFamily string `json:"product_family"`
	ProductStatus string `json:"product_status"`
	Date          string `json:"date"`
	Lot           string `json:"lot"`
	Quantity      int64  `json:"quantity_milli"`
	Unit          string `json:"unit"`
	Notes         string `json:"notes"`
	Revision      int    `json:"revision"`
	CreatedAt     string `json:"created_at"`
	CreatedBy     string `json:"created_by"`
	UpdatedAt     string `json:"updated_at"`
	Voided        bool   `json:"voided"`
	VoidReason    string `json:"void_reason"`
	VoidedAt      string `json:"voided_at"`
}
type QuantityTotal struct {
	Unit     string
	Quantity int64
}

func findProduction(d *Database, id string) *Production {
	for i := range d.Production {
		if d.Production[i].ID == id {
			return &d.Production[i]
		}
	}
	return nil
}
func quantity(n int64) string {
	if n < 0 {
		return "−" + quantity(-n)
	}
	whole := n / 1000
	fraction := strings.TrimRight(fmt.Sprintf("%03d", n%1000), "0")
	s := strconv.FormatInt(whole, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	if fraction != "" {
		s += "," + fraction
	}
	return s
}
func quantityInput(n int64) string { return strings.ReplaceAll(quantity(n), ".", "") }
func parseQuantity(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, ",") {
		parts := strings.Split(s, ".")
		if len(parts) == 2 && len(parts[1]) == 3 {
			return 0, fmt.Errorf("Para evitar confusiones, usá coma para decimales (1,250) o indicá los miles como 1.250,000")
		}
	}
	if strings.Contains(s, ",") {
		p := strings.Split(s, ",")
		if len(p) != 2 {
			return 0, fmt.Errorf("Cantidad inválida")
		}
		groups := strings.Split(p[0], ".")
		if len(groups) > 1 {
			if len(groups[0]) < 1 || len(groups[0]) > 3 {
				return 0, fmt.Errorf("Separadores de miles inválidos")
			}
			for _, g := range groups[1:] {
				if len(g) != 3 {
					return 0, fmt.Errorf("Separadores de miles inválidos")
				}
			}
		}
		s = strings.ReplaceAll(p[0], ".", "") + "." + p[1]
	}
	p := strings.Split(s, ".")
	if len(p) > 2 || p[0] == "" {
		return 0, fmt.Errorf("Ingresá una cantidad positiva con hasta tres decimales")
	}
	fraction := "000"
	if len(p) == 2 {
		if len(p[1]) == 0 || len(p[1]) > 3 {
			return 0, fmt.Errorf("La cantidad admite hasta tres decimales")
		}
		fraction = p[1] + strings.Repeat("0", 3-len(p[1]))
	}
	digits := p[0] + fraction
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("Ingresá una cantidad positiva, sin signos ni unidad en el campo numérico")
		}
	}
	n, e := strconv.ParseInt(digits, 10, 64)
	if e != nil || n <= 0 || n > 999999999999 {
		return 0, fmt.Errorf("La cantidad debe ser mayor que cero y menor que 1.000.000.000")
	}
	return n, nil
}
func productionFilters(records []Production, q, product, from, to, status string) []Production {
	out := []Production{}
	for _, p := range records {
		if product != "" && p.ProductID != product {
			continue
		}
		if from != "" && p.Date < from {
			continue
		}
		if to != "" && p.Date > to {
			continue
		}
		if status == "voided" && !p.Voided {
			continue
		}
		if status != "all" && status != "voided" && p.Voided {
			continue
		}
		if q != "" && !contains(p.ProductName+" "+p.ProductCode+" "+p.Lot+" "+p.Notes, q) {
			continue
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date > out[j].Date
		}
		if out[i].CreatedAt != out[j].CreatedAt {
			return out[i].CreatedAt > out[j].CreatedAt
		}
		return out[i].ID > out[j].ID
	})
	return out
}
func productionTotals(rows []Production) []QuantityTotal {
	m := map[string]int64{}
	for _, p := range rows {
		if !p.Voided {
			m[p.Unit] += p.Quantity
		}
	}
	out := []QuantityTotal{}
	for _, unit := range []string{"kg", "L", "unidad"} {
		if n, ok := m[unit]; ok {
			out = append(out, QuantityTotal{unit, n})
		}
	}
	return out
}
func (s *Server) productionPage(w http.ResponseWriter, r *http.Request, sess Session, d Database) {
	p := Page{CSRF: sess.CSRF, Message: r.URL.Query().Get("message"), Query: strings.TrimSpace(r.URL.Query().Get("q")), Today: time.Now().Format("2006-01-02"), SelectedProduct: r.URL.Query().Get("product"), DateFrom: r.URL.Query().Get("from"), DateTo: r.URL.Query().Get("to"), ProductionFilter: r.URL.Query().Get("status")}
	p.Products = append([]Product{}, d.Products...)
	sort.Slice(p.Products, func(i, j int) bool { return p.Products[i].Name < p.Products[j].Name })
	switch r.URL.Path {
	case "/production", "/production-export":
		p.Page = "production"
		p.Title = "Producción"
		for _, date := range []string{p.DateFrom, p.DateTo} {
			if date != "" {
				if _, e := time.Parse("2006-01-02", date); e != nil {
					p.Error = "Revisá las fechas del filtro"
				}
			}
		}
		if p.DateFrom != "" && p.DateTo != "" && p.DateFrom > p.DateTo {
			p.Error = "La fecha desde debe ser anterior o igual a la fecha hasta"
		}
		if p.Error != "" {
			s.render(w, p, 400)
			return
		}
		rows := productionFilters(d.Production, p.Query, p.SelectedProduct, p.DateFrom, p.DateTo, p.ProductionFilter)
		p.Count = len(rows)
		p.QuantityTotals = productionTotals(rows)
		for _, row := range rows {
			if row.Voided {
				p.VoidedProduction++
			} else {
				p.ActiveProduction++
			}
		}
		if r.URL.Path == "/production-export" {
			s.exportProduction(w, rows)
			return
		}
		p.PageNo, _ = strconv.Atoi(r.URL.Query().Get("page"))
		p.PageNo = max(1, p.PageNo)
		p.Pages = max(1, (len(rows)+49)/50)
		p.PageNo = min(p.PageNo, p.Pages)
		start := (p.PageNo - 1) * 50
		p.ProductionRows = rows[start:min(start+50, len(rows))]
		query := r.URL.Query()
		query.Del("page")
		p.ExportURL = "/production-export?" + query.Encode()
		query.Set("page", strconv.Itoa(p.PageNo-1))
		if p.PageNo > 1 {
			p.Prev = "/production?" + query.Encode()
		}
		query.Set("page", strconv.Itoa(p.PageNo+1))
		if p.PageNo < p.Pages {
			p.Next = "/production?" + query.Encode()
		}
	case "/production-new":
		p.Page = "production-form"
		p.Title = "Registrar producción"
		p.ProductionRecord = Production{ID: newID(), Date: p.Today, ProductID: p.SelectedProduct}
		if prod := findProduct(&d, p.SelectedProduct); prod != nil {
			p.ProductionRecord.Unit = prod.Unit
		}
		if p.ProductionRecord.Unit == "sin definir" {
			p.ProductionRecord.Unit = ""
		}
		p.Products = productionOptions(d.Products, "")
	case "/production-record":
		row := findProduction(&d, r.URL.Query().Get("id"))
		if row == nil {
			http.NotFound(w, r)
			return
		}
		p.ProductionRecord = *row
		p.Title = "Lote " + row.Lot
		p.Page = "production-record"
		p.QuantityInput = quantityInput(row.Quantity)
		if r.URL.Query().Get("edit") == "1" && !row.Voided {
			p.Page = "production-form"
			p.Title = "Editar producción"
		}
		p.Products = productionOptions(d.Products, row.ProductID)
	}
	s.render(w, p, 200)
}
func productionOptions(products []Product, current string) []Product {
	out := []Product{}
	for _, p := range products {
		if p.Status != "archived" || p.ID == current {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func (s *Server) saveProduction(w http.ResponseWriter, r *http.Request, sess Session) {
	f := r.PostForm
	rev, e := strconv.Atoi(f.Get("revision"))
	if e != nil || rev < 0 || len(f.Get("id")) != 32 {
		http.Error(w, "Formulario de producción inválido", 400)
		return
	}
	incoming := Production{ID: f.Get("id"), ProductID: f.Get("product_id"), Date: f.Get("date"), Lot: strings.TrimSpace(f.Get("lot")), Unit: f.Get("unit"), Notes: strings.TrimSpace(f.Get("notes"))}
	err := s.store.change(func(d *Database) error {
		old := findProduction(d, incoming.ID)
		if rev == 0 && old != nil {
			return nil
		}
		if rev > 0 && (old == nil || old.Revision != rev) {
			return fmt.Errorf("El registro cambió en otra pestaña. Conservá tus datos y revisá la versión actual")
		}
		if old != nil && old.Voided {
			return fmt.Errorf("No se puede modificar una producción anulada")
		}
		product := findProduct(d, incoming.ProductID)
		if product == nil {
			return fmt.Errorf("Seleccioná un producto del catálogo")
		}
		if product.Status == "archived" && (old == nil || old.ProductID != product.ID) {
			return fmt.Errorf("El producto está archivado; seleccioná uno disponible")
		}
		date, e := time.Parse("2006-01-02", incoming.Date)
		if e != nil || date.Year() < 1900 || incoming.Date > time.Now().Format("2006-01-02") {
			return fmt.Errorf("La fecha de fabricación debe ser válida y no puede ser futura")
		}
		if incoming.Lot == "" || len(incoming.Lot) > 100 || strings.ContainsAny(incoming.Lot, "\r\n\t") {
			return fmt.Errorf("Completá el lote en una sola línea, con hasta 100 caracteres")
		}
		for _, other := range d.Production {
			if other.ID != incoming.ID && !other.Voided && other.ProductID == incoming.ProductID && strings.EqualFold(strings.TrimSpace(other.Lot), incoming.Lot) {
				return fmt.Errorf("Ya existe una producción activa de este producto con ese lote. Buscala y editá el registro existente si corresponde")
			}
		}
		n, e := parseQuantity(f.Get("quantity"))
		if e != nil {
			return e
		}
		if !validOption(incoming.Unit, "kg", "L", "unidad") {
			return fmt.Errorf("Seleccioná la unidad de la cantidad producida")
		}
		if incoming.Unit == "unidad" && n%1000 != 0 {
			return fmt.Errorf("La cantidad en unidades debe ser un número entero")
		}
		if len(incoming.Notes) > 5000 {
			return fmt.Errorf("Las observaciones admiten hasta 5000 caracteres")
		}
		incoming.Quantity = n
		incoming.Revision = rev + 1
		incoming.UpdatedAt = time.Now().Format(time.RFC3339)
		incoming.ProductName = product.Name
		incoming.ProductCode = product.Code
		incoming.ProductFamily = product.Family
		incoming.ProductStatus = product.Status
		action := "Producción registrada"
		if old != nil {
			incoming.CreatedAt = old.CreatedAt
			incoming.CreatedBy = old.CreatedBy
			if old.ProductID == incoming.ProductID {
				incoming.ProductName = old.ProductName
				incoming.ProductCode = old.ProductCode
				incoming.ProductFamily = old.ProductFamily
				incoming.ProductStatus = old.ProductStatus
			}
			before := *old
			after := incoming
			action = "Producción actualizada"
			d.Audits = append(d.Audits, Audit{At: incoming.UpdatedAt, User: loginUser, Action: action, ProductionID: incoming.ID, ProductID: incoming.ProductID, Detail: incoming.ProductName + " · Lote " + incoming.Lot + " · " + quantity(incoming.Quantity) + " " + incoming.Unit, BeforeProduction: &before, AfterProduction: &after})
			*old = incoming
		} else {
			incoming.CreatedAt = incoming.UpdatedAt
			incoming.CreatedBy = loginUser
			d.Production = append(d.Production, incoming)
			after := incoming
			d.Audits = append(d.Audits, Audit{At: incoming.UpdatedAt, User: loginUser, Action: action, ProductionID: incoming.ID, ProductID: incoming.ProductID, Detail: incoming.ProductName + " · Lote " + incoming.Lot + " · " + quantity(incoming.Quantity) + " " + incoming.Unit, AfterProduction: &after})
		}
		return validateInventory(*d)
	})
	if err != nil {
		incoming.Revision = rev
		s.render(w, Page{Page: "production-form", Title: "Revisar producción", CSRF: sess.CSRF, Today: time.Now().Format("2006-01-02"), ProductionRecord: incoming, QuantityInput: f.Get("quantity"), Products: productionOptions(s.store.snapshot().Products, incoming.ProductID), Error: err.Error()}, 400)
		return
	}
	http.Redirect(w, r, "/production-record?id="+url.QueryEscape(incoming.ID)+"&message="+url.QueryEscape("Producción guardada. Stock actualizado."), 303)
}
func (s *Server) voidProduction(w http.ResponseWriter, r *http.Request, sess Session) {
	id := r.PostForm.Get("id")
	rev, _ := strconv.Atoi(r.PostForm.Get("revision"))
	reason := strings.TrimSpace(r.PostForm.Get("reason"))
	err := s.store.change(func(d *Database) error {
		row := findProduction(d, id)
		if row == nil {
			return fmt.Errorf("Registro de producción no encontrado")
		}
		if row.Voided {
			return nil
		}
		if row.Revision != rev {
			return fmt.Errorf("El registro cambió; volvé a abrirlo antes de anular")
		}
		if len(reason) < 5 || len(reason) > 1000 {
			return fmt.Errorf("Indicá un motivo de anulación de 5 a 1000 caracteres")
		}
		before := *row
		row.Voided = true
		row.VoidReason = reason
		row.VoidedAt = time.Now().Format(time.RFC3339)
		row.UpdatedAt = row.VoidedAt
		row.Revision++
		after := *row
		d.Audits = append(d.Audits, Audit{At: row.VoidedAt, User: loginUser, Action: "Producción anulada", ProductionID: id, ProductID: row.ProductID, Detail: row.ProductName + " · Lote " + row.Lot + " · " + reason, BeforeProduction: &before, AfterProduction: &after})
		return validateInventory(*d)
	})
	if err != nil {
		s.render(w, Page{Page: "error", Title: "No se anuló la producción", CSRF: sess.CSRF, Error: err.Error(), Draft: r.PostForm}, 400)
		return
	}
	http.Redirect(w, r, "/production-record?id="+url.QueryEscape(id)+"&message="+url.QueryEscape("Producción anulada. Stock actualizado; se conserva el registro."), 303)
}
func (s *Server) exportProduction(w http.ResponseWriter, rows []Production) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="produccion-tecnolac.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	c := csv.NewWriter(w)
	c.Comma = ';'
	_ = c.Write([]string{"Fecha", "Producto al registrar", "Código al registrar", "Lote", "Cantidad", "Unidad", "Estado", "Observaciones", "Motivo anulación", "ID"})
	for _, p := range rows {
		status := "Registrada"
		if p.Voided {
			status = "Anulada"
		}
		row := []string{p.Date, p.ProductName, p.ProductCode, p.Lot, quantity(p.Quantity), p.Unit, status, p.Notes, p.VoidReason, p.ID}
		for i := range row {
			row[i] = csvSafe(row[i])
		}
		_ = c.Write(row)
	}
	c.Flush()
}
