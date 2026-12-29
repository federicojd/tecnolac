package main

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"
)

type FormulaDemoRow struct {
	Code, Name string
	Percent    int64 // hundredths of one percent
	Quantity   int64 // thousandths of kg
}
type FormulaDemoRevision struct {
	Number     int
	Label, URL string
	Selected   bool
}
type FormulaDemo struct {
	Product          Product
	Products         []Product
	BatchKG, Version int
	Rows             []FormulaDemoRow
	History          []FormulaDemoRevision
}

// Illustrative data only: no manufacturing formulas or prices are stored here.
func (s *Server) formulaDemoPage(w http.ResponseWriter, r *http.Request, sess Session) {
	if environment() != "development" {
		http.NotFound(w, r)
		return
	}
	d := s.store.snapshot()
	product := findProduct(&d, r.URL.Query().Get("product"))
	if product == nil {
		product = findProduct(&d, "seed-tecnofung")
	}
	if product == nil {
		http.NotFound(w, r)
		return
	}
	batch := 500
	var err error
	if value := r.URL.Query().Get("batch"); value != "" {
		batch, err = strconv.Atoi(value)
	}
	if err != nil || batch < 1 || batch > 100000 {
		http.Error(w, "Para esta demo, indicá entre 1 y 100000 kg enteros.", 400)
		return
	}
	version := 3
	if value := r.URL.Query().Get("version"); value != "" {
		version, err = strconv.Atoi(value)
	}
	if err != nil || version < 1 || version > 3 {
		http.Error(w, "Versión de ejemplo inválida", 400)
		return
	}
	demo := &FormulaDemo{Product: *product, Products: append([]Product(nil), d.Products...), BatchKG: batch, Version: version}
	sort.Slice(demo.Products, func(i, j int) bool { return demo.Products[i].Name < demo.Products[j].Name })
	percentages := map[int][]int64{1: {6800, 600, 200, 300, 100, 2000}, 2: {6900, 500, 200, 300, 100, 2000}, 3: {7000, 500, 200, 300, 100, 1900}}
	names := []string{"Base A · ejemplo", "Componente B · ejemplo", "Componente C · ejemplo", "Componente D · ejemplo", "Componente E · ejemplo", "Vehículo F · ejemplo"}
	for i, percent := range percentages[version] {
		demo.Rows = append(demo.Rows, FormulaDemoRow{Code: "MP-00" + strconv.Itoa(i+1), Name: names[i], Percent: percent, Quantity: int64(batch) * 1000 * percent / 10000})
	}
	for v := 3; v >= 1; v-- {
		q := url.Values{"product": {product.ID}, "batch": {strconv.Itoa(batch)}, "version": {strconv.Itoa(v)}}
		label := "Histórica · Ejemplo"
		if v == 3 {
			label = "Borrador · Ejemplo"
		}
		demo.History = append(demo.History, FormulaDemoRevision{Number: v, Label: label, URL: "/formula-demo?" + q.Encode(), Selected: v == version})
	}
	s.render(w, Page{Page: "formula-demo", Title: "Fórmulas de producto", CSRF: sess.CSRF, FormulaDemo: demo}, 200)
}
