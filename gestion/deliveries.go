package main

import (
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Delivery struct {
	ID          string `json:"id"`
	ClientID    string `json:"client_id"`
	ClientName  string `json:"client_name"`
	ProductID   string `json:"product_id"`
	ProductName string `json:"product_name"`
	ProductCode string `json:"product_code"`
	Lot         string `json:"lot"`
	Unit        string `json:"unit"`
	Quantity    int64  `json:"quantity_milli"`
	Date        string `json:"date"`
	Reference   string `json:"reference"`
	Notes       string `json:"notes"`
	Revision    int    `json:"revision"`
	CreatedAt   string `json:"created_at"`
	CreatedBy   string `json:"created_by"`
	UpdatedAt   string `json:"updated_at"`
	Voided      bool   `json:"voided"`
	VoidReason  string `json:"void_reason"`
	VoidedAt    string `json:"voided_at"`
}
type DeliveryStockOption struct {
	Token string
	StockRow
}

func inventoryKey(product, lot, unit string) stockKey {
	return stockKey{product, strings.ToUpper(strings.TrimSpace(lot)), unit}
}
func stockToken(row StockRow) string {
	b, _ := json.Marshal([]string{row.ProductID, row.Lot, row.Unit})
	return base64.RawURLEncoding.EncodeToString(b)
}
func decodeStockToken(token string) (stockKey, error) {
	b, e := base64.RawURLEncoding.DecodeString(token)
	if e != nil {
		return stockKey{}, fmt.Errorf("Seleccioná un producto y lote del stock")
	}
	var parts []string
	if e = json.Unmarshal(b, &parts); e != nil || len(parts) != 3 || parts[0] == "" || strings.TrimSpace(parts[1]) == "" || !validOption(parts[2], "kg", "L", "unidad") {
		return stockKey{}, fmt.Errorf("El lote seleccionado no es válido")
	}
	return stockKey{parts[0], strings.TrimSpace(parts[1]), parts[2]}, nil
}
func findDelivery(d *Database, id string) *Delivery {
	for i := range d.Deliveries {
		if d.Deliveries[i].ID == id {
			return &d.Deliveries[i]
		}
	}
	return nil
}

// Valida el saldo acumulado por día, dentro de la misma transacción que modifica el registro.
// Las entradas del día quedan disponibles para las entregas de ese día.
func validateInventory(d Database) error {
	events := map[stockKey]map[string]int64{}
	add := func(key stockKey, date string, n int64) {
		if events[key] == nil {
			events[key] = map[string]int64{}
		}
		events[key][date] += n
	}
	for _, p := range d.Production {
		if !p.Voided {
			add(inventoryKey(p.ProductID, p.Lot, p.Unit), p.Date, p.Quantity)
		}
	}
	for _, delivery := range d.Deliveries {
		if !delivery.Voided {
			add(inventoryKey(delivery.ProductID, delivery.Lot, delivery.Unit), delivery.Date, -delivery.Quantity)
		}
	}
	keys := []stockKey{}
	for key := range events {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j]) })
	for _, key := range keys {
		days := []string{}
		for day := range events[key] {
			days = append(days, day)
		}
		sort.Strings(days)
		var balance int64
		for _, day := range days {
			balance += events[key][day]
			if balance < 0 {
				name := key.ProductID
				if product := findProduct(&d, key.ProductID); product != nil {
					name = product.Name
				}
				return fmt.Errorf("Stock insuficiente para %s, lote %s (%s), al %s. El cambio dejaría un faltante de %s %s; revisá cantidades y fechas de producción y entrega", name, key.Lot, key.Unit, day, quantity(-balance), key.Unit)
			}
		}
	}
	return nil
}
func deliveryOptions(d Database, editID, selected string) []DeliveryStockOption {
	filtered := []Delivery{}
	for _, delivery := range d.Deliveries {
		if delivery.ID != editID {
			filtered = append(filtered, delivery)
		}
	}
	d.Deliveries = filtered
	rows := stockRows(d)
	out := []DeliveryStockOption{}
	selectedKey, decodeErr := decodeStockToken(selected)
	found := false
	for _, row := range rows {
		matches := decodeErr == nil && inventoryKey(row.ProductID, row.Lot, row.Unit) == inventoryKey(selectedKey.ProductID, selectedKey.Lot, selectedKey.Unit)
		if row.Quantity > 0 || matches {
			out = append(out, DeliveryStockOption{stockToken(row), row})
			if matches {
				found = true
				out[len(out)-1].Token = selected
			}
		}
	}
	if !found && decodeErr == nil {
		product := findProduct(&d, selectedKey.ProductID)
		if product != nil {
			row := StockRow{ProductID: product.ID, ProductName: product.Name, Lot: selectedKey.Lot, Unit: selectedKey.Unit}
			out = append(out, DeliveryStockOption{selected, row})
		}
	}
	return out
}
func clientOptions(d Database) []Account {
	out := []Account{}
	for _, a := range d.Accounts {
		if a.Kind == "cliente" {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].SourceRange < out[j].SourceRange
	})
	return out
}
func deliveryFilters(rows []Delivery, q, client, from, to, status string) []Delivery {
	out := []Delivery{}
	for _, row := range rows {
		if client != "" && row.ClientID != client {
			continue
		}
		if from != "" && row.Date < from || to != "" && row.Date > to {
			continue
		}
		if status == "voided" && !row.Voided || status != "voided" && status != "all" && row.Voided {
			continue
		}
		if q != "" && !contains(row.ClientName+" "+row.ProductName+" "+row.ProductCode+" "+row.Lot+" "+row.Reference+" "+row.Notes, q) {
			continue
		}
		out = append(out, row)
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
func (s *Server) deliveryPage(w http.ResponseWriter, r *http.Request, sess Session, d Database) {
	p := Page{CSRF: sess.CSRF, Message: r.URL.Query().Get("message"), Today: time.Now().Format("2006-01-02"), Query: strings.TrimSpace(r.URL.Query().Get("q")), SelectedClient: r.URL.Query().Get("client"), DateFrom: r.URL.Query().Get("from"), DateTo: r.URL.Query().Get("to"), DeliveryFilter: r.URL.Query().Get("status"), Clients: clientOptions(d)}
	switch r.URL.Path {
	case "/deliveries", "/delivery-export":
		p.Page = "deliveries"
		p.Title = "Entregas a clientes"
		p.PageNo = 1
		p.Pages = 1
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
		rows := deliveryFilters(d.Deliveries, p.Query, p.SelectedClient, p.DateFrom, p.DateTo, p.DeliveryFilter)
		p.Count = len(rows)
		totals := map[string]int64{}
		clients := map[string]bool{}
		for _, row := range rows {
			if !row.Voided {
				p.ActiveDeliveries++
				totals[row.Unit] += row.Quantity
				clients[row.ClientID] = true
			}
		}
		p.DeliveryClientCount = len(clients)
		p.QuantityTotals = stockQuantities(totals)
		if r.URL.Path == "/delivery-export" {
			s.exportDeliveries(w, rows)
			return
		}
		q := r.URL.Query()
		q.Del("page")
		p.ExportURL = "/delivery-export?" + q.Encode()
		p.PageNo, _ = strconv.Atoi(r.URL.Query().Get("page"))
		p.PageNo = max(1, p.PageNo)
		p.Pages = max(1, (len(rows)+49)/50)
		p.PageNo = min(p.PageNo, p.Pages)
		start := (p.PageNo - 1) * 50
		p.DeliveryRows = rows[start:min(start+50, len(rows))]
		q.Set("page", strconv.Itoa(p.PageNo-1))
		if p.PageNo > 1 {
			p.Prev = "/deliveries?" + q.Encode()
		}
		q.Set("page", strconv.Itoa(p.PageNo+1))
		if p.PageNo < p.Pages {
			p.Next = "/deliveries?" + q.Encode()
		}
	case "/delivery-new":
		p.Page = "delivery-form"
		p.Title = "Registrar entrega"
		p.DeliveryRecord = Delivery{ID: newID(), Date: p.Today, ClientID: p.SelectedClient}
		if product, lot, unit := r.URL.Query().Get("product"), r.URL.Query().Get("lot"), r.URL.Query().Get("unit"); product != "" && lot != "" && unit != "" {
			p.StockSelection = stockToken(StockRow{ProductID: product, Lot: lot, Unit: unit})
		}
		p.DeliveryStockOptions = deliveryOptions(d, "", p.StockSelection)
	case "/delivery-record":
		row := findDelivery(&d, r.URL.Query().Get("id"))
		if row == nil {
			http.NotFound(w, r)
			return
		}
		p.Page = "delivery-record"
		p.Title = "Entrega · " + row.ClientName
		p.DeliveryRecord = *row
		p.QuantityInput = quantityInput(row.Quantity)
		p.StockSelection = stockToken(StockRow{ProductID: row.ProductID, Lot: row.Lot, Unit: row.Unit})
		p.DeliveryStockOptions = deliveryOptions(d, row.ID, p.StockSelection)
		if r.URL.Query().Get("edit") == "1" && !row.Voided {
			p.Page = "delivery-form"
			p.Title = "Editar entrega"
		}
	}
	s.render(w, p, 200)
}
func (s *Server) saveDelivery(w http.ResponseWriter, r *http.Request, sess Session) {
	f := r.PostForm
	rev, e := strconv.Atoi(f.Get("revision"))
	if e != nil || rev < 0 || len(f.Get("id")) != 32 {
		http.Error(w, "Formulario de entrega inválido", 400)
		return
	}
	incoming := Delivery{ID: f.Get("id"), ClientID: f.Get("client_id"), Date: f.Get("date"), Reference: strings.TrimSpace(f.Get("reference")), Notes: strings.TrimSpace(f.Get("notes"))}
	err := s.store.change(func(d *Database) error {
		old := findDelivery(d, incoming.ID)
		if rev == 0 && old != nil {
			return nil
		}
		if rev > 0 && (old == nil || old.Revision != rev) {
			return fmt.Errorf("La entrega cambió en otra pestaña. Conservá tus datos y revisá el registro actual")
		}
		if old != nil && old.Voided {
			return fmt.Errorf("No se puede modificar una entrega anulada")
		}
		client := findAccount(d, incoming.ClientID)
		if client == nil || client.Kind != "cliente" {
			return fmt.Errorf("Seleccioná un cliente válido")
		}
		key, e := decodeStockToken(f.Get("stock_key"))
		if e != nil {
			return e
		}
		product := findProduct(d, key.ProductID)
		if product == nil {
			return fmt.Errorf("El producto seleccionado no existe en el catálogo")
		}
		incoming.ProductID = key.ProductID
		incoming.Lot = key.Lot
		incoming.Unit = key.Unit
		stock := stockFilter(stockRows(*d), "", incoming.ProductID, incoming.Lot, incoming.Unit)
		if len(stock) != 1 {
			return fmt.Errorf("No hay producción activa para el producto, lote y unidad seleccionados")
		}
		incoming.Lot = stock[0].Lot
		n, e := parseQuantity(f.Get("quantity"))
		if e != nil {
			return e
		}
		if incoming.Unit == "unidad" && n%1000 != 0 {
			return fmt.Errorf("La cantidad en unidades debe ser entera")
		}
		incoming.Quantity = n
		date, e := time.Parse("2006-01-02", incoming.Date)
		if e != nil || date.Year() < 1900 || incoming.Date > time.Now().Format("2006-01-02") {
			return fmt.Errorf("La fecha de entrega debe ser válida y no puede ser futura")
		}
		if len(incoming.Reference) > 200 || len(incoming.Notes) > 5000 {
			return fmt.Errorf("La referencia admite hasta 200 caracteres y las observaciones hasta 5000")
		}
		incoming.ClientName = client.Name
		incoming.ProductName = product.Name
		incoming.ProductCode = product.Code
		incoming.Revision = rev + 1
		incoming.UpdatedAt = time.Now().Format(time.RFC3339)
		var before *Delivery
		action := "Entrega registrada"
		if old != nil {
			copy := *old
			before = &copy
			incoming.CreatedAt = old.CreatedAt
			incoming.CreatedBy = old.CreatedBy
			if old.ClientID == incoming.ClientID {
				incoming.ClientName = old.ClientName
			}
			if old.ProductID == incoming.ProductID {
				incoming.ProductName = old.ProductName
				incoming.ProductCode = old.ProductCode
			}
			*old = incoming
			action = "Entrega actualizada"
		} else {
			incoming.CreatedAt = incoming.UpdatedAt
			incoming.CreatedBy = loginUser
			d.Deliveries = append(d.Deliveries, incoming)
		}
		if e = validateInventory(*d); e != nil {
			return e
		}
		after := incoming
		d.Audits = append(d.Audits, Audit{At: incoming.UpdatedAt, User: loginUser, Action: action, AccountID: incoming.ClientID, ProductID: incoming.ProductID, DeliveryID: incoming.ID, Detail: incoming.ClientName + " · " + incoming.ProductName + " · Lote " + incoming.Lot + " · " + quantity(incoming.Quantity) + " " + incoming.Unit, BeforeDelivery: before, AfterDelivery: &after})
		return nil
	})
	if err != nil {
		incoming.Revision = rev
		d := s.store.snapshot()
		s.render(w, Page{Page: "delivery-form", Title: "Revisar entrega", CSRF: sess.CSRF, Today: time.Now().Format("2006-01-02"), Clients: clientOptions(d), DeliveryStockOptions: deliveryOptions(d, incoming.ID, f.Get("stock_key")), StockSelection: f.Get("stock_key"), DeliveryRecord: incoming, QuantityInput: f.Get("quantity"), Error: err.Error()}, 400)
		return
	}
	http.Redirect(w, r, "/delivery-record?id="+url.QueryEscape(incoming.ID)+"&message="+url.QueryEscape("Entrega guardada. Stock actualizado."), 303)
}
func (s *Server) voidDelivery(w http.ResponseWriter, r *http.Request, sess Session) {
	id := r.PostForm.Get("id")
	rev, _ := strconv.Atoi(r.PostForm.Get("revision"))
	reason := strings.TrimSpace(r.PostForm.Get("reason"))
	err := s.store.change(func(d *Database) error {
		row := findDelivery(d, id)
		if row == nil {
			return fmt.Errorf("Entrega no encontrada")
		}
		if row.Voided {
			return nil
		}
		if row.Revision != rev {
			return fmt.Errorf("La entrega cambió; volvé a abrirla antes de anular")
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
		if e := validateInventory(*d); e != nil {
			return e
		}
		after := *row
		d.Audits = append(d.Audits, Audit{At: row.VoidedAt, User: loginUser, Action: "Entrega anulada", AccountID: row.ClientID, ProductID: row.ProductID, DeliveryID: id, Detail: row.ClientName + " · Lote " + row.Lot + " · " + reason, BeforeDelivery: &before, AfterDelivery: &after})
		return nil
	})
	if err != nil {
		s.render(w, Page{Page: "error", Title: "No se anuló la entrega", CSRF: sess.CSRF, Error: err.Error(), Draft: r.PostForm}, 400)
		return
	}
	http.Redirect(w, r, "/delivery-record?id="+url.QueryEscape(id)+"&message="+url.QueryEscape("Entrega anulada. Stock restituido."), 303)
}
func (s *Server) exportDeliveries(w http.ResponseWriter, rows []Delivery) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="entregas-tecnolac.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	c := csv.NewWriter(w)
	c.Comma = ';'
	_ = c.Write([]string{"Fecha", "Cliente al registrar", "Producto al registrar", "Código", "Lote", "Cantidad", "Unidad", "Remito / referencia", "Estado", "Observaciones", "Motivo anulación", "ID"})
	for _, row := range rows {
		status := "Registrada"
		if row.Voided {
			status = "Anulada"
		}
		v := []string{row.Date, row.ClientName, row.ProductName, row.ProductCode, row.Lot, quantity(row.Quantity), row.Unit, row.Reference, status, row.Notes, row.VoidReason, row.ID}
		for i := range v {
			v[i] = csvSafe(v[i])
		}
		_ = c.Write(v)
	}
	c.Flush()
}
