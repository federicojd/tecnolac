package main

import (
	"encoding/csv"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// Stock se deriva de la producción activa menos las entregas activas. No se mantienen dos saldos que puedan desincronizarse.
type StockRow struct {
	Produced, Delivered                                               int64
	Deliveries                                                        []Delivery
	ProductID, ProductName, ProductCode, ProductFamily, ProductStatus string
	Lot, Unit, FirstDate, LastDate, UpdatedAt                         string
	Quantity                                                          int64
	Sources                                                           []Production
}
type StockProduct struct {
	ProductID, ProductName, ProductCode, ProductFamily, ProductStatus string
	Lots                                                              int
	Quantities                                                        []QuantityTotal
}
type stockKey struct{ ProductID, Lot, Unit string }

func stockRows(d Database) []StockRow {
	products := map[string]Product{}
	for _, p := range d.Products {
		products[p.ID] = p
	}
	groups := map[stockKey]*StockRow{}
	for _, p := range d.Production {
		if p.Voided {
			continue
		}
		key := stockKey{p.ProductID, strings.ToUpper(strings.TrimSpace(p.Lot)), p.Unit}
		row := groups[key]
		if row == nil {
			row = &StockRow{ProductID: p.ProductID, ProductName: p.ProductName, ProductCode: p.ProductCode, ProductFamily: p.ProductFamily, ProductStatus: p.ProductStatus, Lot: p.Lot, Unit: p.Unit, FirstDate: p.Date, LastDate: p.Date}
			if product, ok := products[p.ProductID]; ok {
				row.ProductName = product.Name
				row.ProductCode = product.Code
				row.ProductFamily = product.Family
				row.ProductStatus = product.Status
			}
			groups[key] = row
		}
		row.Quantity += p.Quantity
		row.Produced += p.Quantity
		row.FirstDate = min(row.FirstDate, p.Date)
		row.LastDate = max(row.LastDate, p.Date)
		row.UpdatedAt = max(row.UpdatedAt, p.UpdatedAt)
		row.Sources = append(row.Sources, p)
	}
	for _, delivery := range d.Deliveries {
		if delivery.Voided {
			continue
		}
		key := inventoryKey(delivery.ProductID, delivery.Lot, delivery.Unit)
		row := groups[key]
		if row == nil {
			row = &StockRow{ProductID: delivery.ProductID, ProductName: delivery.ProductName, ProductCode: delivery.ProductCode, Lot: delivery.Lot, Unit: delivery.Unit}
			if product, ok := products[delivery.ProductID]; ok {
				row.ProductName = product.Name
				row.ProductCode = product.Code
				row.ProductFamily = product.Family
				row.ProductStatus = product.Status
			}
			groups[key] = row
		}
		row.Quantity -= delivery.Quantity
		row.Delivered += delivery.Quantity
		row.Deliveries = append(row.Deliveries, delivery)
		row.UpdatedAt = max(row.UpdatedAt, delivery.UpdatedAt)
	}
	out := []StockRow{}
	for _, row := range groups {
		sort.SliceStable(row.Sources, func(i, j int) bool {
			if row.Sources[i].Date != row.Sources[j].Date {
				return row.Sources[i].Date > row.Sources[j].Date
			}
			return row.Sources[i].ID < row.Sources[j].ID
		})
		sort.SliceStable(row.Deliveries, func(i, j int) bool {
			if row.Deliveries[i].Date != row.Deliveries[j].Date {
				return row.Deliveries[i].Date > row.Deliveries[j].Date
			}
			return row.Deliveries[i].ID < row.Deliveries[j].ID
		})
		out = append(out, *row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProductName != out[j].ProductName {
			return out[i].ProductName < out[j].ProductName
		}
		if out[i].ProductID != out[j].ProductID {
			return out[i].ProductID < out[j].ProductID
		}
		if out[i].Lot != out[j].Lot {
			return out[i].Lot < out[j].Lot
		}
		return out[i].Unit < out[j].Unit
	})
	return out
}
func stockFilter(rows []StockRow, q, product, lot, unit string) []StockRow {
	out := []StockRow{}
	for _, row := range rows {
		if product != "" && row.ProductID != product {
			continue
		}
		if lot != "" && !strings.EqualFold(strings.TrimSpace(lot), strings.TrimSpace(row.Lot)) {
			continue
		}
		if unit != "" && row.Unit != unit {
			continue
		}
		search := row.ProductName + " " + row.ProductCode + " " + row.ProductFamily + " " + row.Lot
		for _, source := range row.Sources {
			search += " " + source.ProductName + " " + source.ProductCode
		}
		if q != "" && !contains(search, q) {
			continue
		}
		out = append(out, row)
	}
	return out
}
func stockSummary(rows []StockRow) ([]StockProduct, []QuantityTotal) {
	groups := map[string]*StockProduct{}
	quantities := map[string]map[string]int64{}
	totals := map[string]int64{}
	for _, row := range rows {
		if groups[row.ProductID] == nil {
			groups[row.ProductID] = &StockProduct{ProductID: row.ProductID, ProductName: row.ProductName, ProductCode: row.ProductCode, ProductFamily: row.ProductFamily, ProductStatus: row.ProductStatus}
			quantities[row.ProductID] = map[string]int64{}
		}
		groups[row.ProductID].Lots++
		quantities[row.ProductID][row.Unit] += row.Quantity
		totals[row.Unit] += row.Quantity
	}
	out := []StockProduct{}
	for id, p := range groups {
		p.Quantities = stockQuantities(quantities[id])
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ProductName != out[j].ProductName {
			return out[i].ProductName < out[j].ProductName
		}
		return out[i].ProductID < out[j].ProductID
	})
	return out, stockQuantities(totals)
}
func stockQuantities(values map[string]int64) []QuantityTotal {
	out := []QuantityTotal{}
	for _, unit := range []string{"kg", "L", "unidad"} {
		if n, ok := values[unit]; ok {
			out = append(out, QuantityTotal{Unit: unit, Quantity: n})
		}
	}
	return out
}
func (s *Server) stockPage(w http.ResponseWriter, r *http.Request, sess Session, d Database) {
	p := Page{Page: "stock", Title: "Stock", CSRF: sess.CSRF, Query: strings.TrimSpace(r.URL.Query().Get("q")), SelectedProduct: r.URL.Query().Get("product"), StockUnit: r.URL.Query().Get("unit"), StockLotFilter: r.URL.Query().Get("lot"), StockView: r.URL.Query().Get("view")}
	p.Products = append([]Product{}, d.Products...)
	sort.Slice(p.Products, func(i, j int) bool { return p.Products[i].Name < p.Products[j].Name })
	rows := stockRows(d)
	if r.URL.Path == "/stock-lot" {
		match := stockFilter(rows, "", p.SelectedProduct, p.StockLotFilter, p.StockUnit)
		if p.SelectedProduct == "" || p.StockLotFilter == "" || p.StockUnit == "" || len(match) != 1 {
			http.NotFound(w, r)
			return
		}
		p.Page = "stock-lot"
		p.StockLot = match[0]
		p.Title = "Stock · Lote " + p.StockLot.Lot
		p.ProductionRows = p.StockLot.Sources
		p.DeliveryRows = p.StockLot.Deliveries
		s.render(w, p, 200)
		return
	}
	rows = stockFilter(rows, p.Query, p.SelectedProduct, p.StockLotFilter, p.StockUnit)
	summary, totals := stockSummary(rows)
	p.StockProductCount = len(summary)
	p.StockLotCount = len(rows)
	p.QuantityTotals = totals
	if r.URL.Path == "/stock-export" {
		s.exportStock(w, rows)
		return
	}
	q := r.URL.Query()
	q.Del("page")
	p.ExportURL = "/stock-export?" + q.Encode()
	q.Set("view", "lots")
	p.StockLotsURL = "/stock?" + q.Encode()
	q.Set("view", "products")
	p.StockProductsURL = "/stock?" + q.Encode()
	if p.StockView == "products" {
		p.Count = len(summary)
	} else {
		p.StockView = "lots"
		p.Count = len(rows)
	}
	p.PageNo, _ = strconv.Atoi(r.URL.Query().Get("page"))
	p.PageNo = max(1, p.PageNo)
	p.Pages = max(1, (p.Count+49)/50)
	p.PageNo = min(p.PageNo, p.Pages)
	start := (p.PageNo - 1) * 50
	if p.StockView == "products" {
		p.StockProducts = summary[start:min(start+50, len(summary))]
	} else {
		p.StockRows = rows[start:min(start+50, len(rows))]
	}
	q = r.URL.Query()
	if p.PageNo > 1 {
		q.Set("page", strconv.Itoa(p.PageNo-1))
		p.Prev = "/stock?" + q.Encode()
	}
	if p.PageNo < p.Pages {
		q.Set("page", strconv.Itoa(p.PageNo+1))
		p.Next = "/stock?" + q.Encode()
	}
	s.render(w, p, 200)
}
func (s *Server) exportStock(w http.ResponseWriter, rows []StockRow) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="stock-tecnolac.csv"`)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	c := csv.NewWriter(w)
	c.Comma = ';'
	_ = c.Write([]string{"Producto actual", "Código actual", "Familia", "Lote", "Producido", "Entregado", "Disponible registrado", "Unidad", "Primera fabricación", "Última fabricación", "Producciones de origen", "Entregas de origen", "Alcance"})
	for _, row := range rows {
		ids := []string{}
		for _, source := range row.Sources {
			ids = append(ids, source.ID)
		}
		deliveryIDs := []string{}
		for _, delivery := range row.Deliveries {
			deliveryIDs = append(deliveryIDs, delivery.ID)
		}
		values := []string{row.ProductName, row.ProductCode, row.ProductFamily, row.Lot, quantity(row.Produced), quantity(row.Delivered), quantity(row.Quantity), row.Unit, row.FirstDate, row.LastDate, strings.Join(ids, ", "), strings.Join(deliveryIDs, ", "), "Producción activa menos entregas activas; sin existencias previas, consumos ni pérdidas"}
		for i := range values {
			values[i] = csvSafe(values[i])
		}
		_ = c.Write(values)
	}
	c.Flush()
}
