package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Product struct {
	FormulaComponents    []FormulaComponent `json:"formula_components,omitempty"`
	FormulaComponentsSet bool               `json:"formula_components_set,omitempty"`
	FormulaBase          string             `json:"formula_base,omitempty"`
	ID                   string             `json:"id"`
	Name                 string             `json:"name"`
	Family               string             `json:"family"`
	Variant              string             `json:"variant"`
	Code                 string             `json:"code"`
	Form                 string             `json:"form"`
	Manufacturing        string             `json:"manufacturing"`
	Description          string             `json:"description"`
	Use                  string             `json:"use"`
	Application          string             `json:"application"`
	Presentation         string             `json:"presentation"`
	Unit                 string             `json:"unit"`
	Antimold             string             `json:"antimold"`
	Natamycin            string             `json:"natamycin"`
	Status               string             `json:"status"`
	Notes                string             `json:"notes"`
	Pending              string             `json:"pending"`
	Source               string             `json:"source"`
	Revision             int                `json:"revision"`
	CreatedAt            string             `json:"created_at"`
	UpdatedAt            string             `json:"updated_at"`
}
type ProductFamily struct {
	Name  string
	Count int
}

func seedProducts(d *Database) error {
	if d.ProductsSeeded {
		return nil
	}
	if len(d.Products) == 0 {
		b, e := assets.ReadFile("web/productos-iniciales.json")
		if e != nil {
			return e
		}
		if e = json.Unmarshal(b, &d.Products); e != nil {
			return e
		}
	}
	d.ProductsSeeded = true
	return nil
}
func findProduct(d *Database, id string) *Product {
	for i := range d.Products {
		if d.Products[i].ID == id {
			return &d.Products[i]
		}
	}
	return nil
}
func productStatus(s string) string {
	switch s {
	case "active":
		return "Revisado"
	case "archived":
		return "Archivado"
	default:
		return "Por confirmar"
	}
}
func triState(s string) string {
	switch s {
	case "yes":
		return "Sí"
	case "no":
		return "No"
	default:
		return "Sin confirmar"
	}
}
func productFamilies(products []Product) []ProductFamily {
	m := map[string]int{}
	for _, p := range products {
		if p.Status != "archived" {
			m[p.Family]++
		} else if _, ok := m[p.Family]; !ok {
			m[p.Family] = 0
		}
	}
	out := []ProductFamily{}
	for k, v := range m {
		out = append(out, ProductFamily{k, v})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
func filterProducts(products []Product, q, family, status string) []Product {
	out := []Product{}
	for _, p := range products {
		if family != "" && p.Family != family {
			continue
		}
		if status == "" && p.Status == "archived" {
			continue
		}
		if status != "" && status != "all" && p.Status != status {
			continue
		}
		text := p.Name + " " + p.Code + " " + p.Family + " " + p.Variant + " " + p.Description + " " + p.Use + " " + p.Notes + " " + p.Pending
		if q != "" && !contains(text, q) {
			continue
		}
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Family != out[j].Family {
			return out[i].Family < out[j].Family
		}
		return out[i].Name < out[j].Name
	})
	return out
}
func validOption(v string, opts ...string) bool {
	for _, o := range opts {
		if v == o {
			return true
		}
	}
	return false
}
func productFromForm(f url.Values) Product {
	return Product{ID: f.Get("id"), Name: strings.TrimSpace(f.Get("name")), Family: strings.TrimSpace(f.Get("family")), Variant: strings.TrimSpace(f.Get("variant")), Code: strings.TrimSpace(f.Get("code")), Form: f.Get("form"), Manufacturing: strings.TrimSpace(f.Get("manufacturing")), Description: strings.TrimSpace(f.Get("description")), Use: strings.TrimSpace(f.Get("use")), Application: strings.TrimSpace(f.Get("application")), Presentation: strings.TrimSpace(f.Get("presentation")), Unit: f.Get("unit"), Antimold: f.Get("antimold"), Natamycin: f.Get("natamycin"), Status: f.Get("status"), Notes: strings.TrimSpace(f.Get("notes")), Pending: strings.TrimSpace(f.Get("pending")), FormulaBase: strings.TrimSpace(f.Get("formula_base"))}
}
func validateProduct(p Product, d Database) error {
	if p.Name == "" || p.Family == "" {
		return fmt.Errorf("Completá el nombre y la familia del producto")
	}
	for _, v := range []string{p.Name, p.Family, p.Variant, p.Code, p.Manufacturing, p.Presentation} {
		if len(v) > 200 {
			return fmt.Errorf("Los nombres, códigos y presentaciones deben tener hasta 200 caracteres")
		}
	}
	for _, v := range []string{p.Description, p.Use, p.Application, p.Notes, p.Pending} {
		if len(v) > 5000 {
			return fmt.Errorf("Los textos descriptivos deben tener hasta 5000 caracteres")
		}
	}
	if len(p.FormulaBase) > 12000 {
		return fmt.Errorf("La fórmula base debe tener hasta 12000 caracteres")
	}
	if !validOption(p.Status, "draft", "active", "archived") || !validOption(p.Antimold, "pending", "yes", "no") || !validOption(p.Natamycin, "pending", "yes", "no") || !validOption(p.Unit, "sin definir", "kg", "L", "unidad") || !validOption(p.Form, "Sin definir", "Polvo", "Líquido", "Sólido", "Otro") {
		return fmt.Errorf("Revisá estado, formato, unidad y características del producto")
	}
	if p.Status == "active" && p.Pending != "" {
		return fmt.Errorf("Resolvé o trasladá a observaciones los puntos pendientes antes de marcar el producto como revisado")
	}
	if p.Code != "" {
		for _, other := range d.Products {
			if other.ID != p.ID && strings.EqualFold(other.Code, p.Code) {
				return fmt.Errorf("El código ya está asignado a %s", other.Name)
			}
		}
	}
	return nil
}
func (s *Server) productPage(w http.ResponseWriter, r *http.Request, sess Session, d Database) {
	p := Page{CSRF: sess.CSRF, Message: r.URL.Query().Get("message"), Query: strings.TrimSpace(r.URL.Query().Get("q")), Family: r.URL.Query().Get("family"), ProductFilter: r.URL.Query().Get("status"), Families: productFamilies(d.Products)}
	switch r.URL.Path {
	case "/products":
		p.Page = "products"
		p.Title = "Productos"
		p.Products = filterProducts(d.Products, p.Query, p.Family, p.ProductFilter)
		p.Count = len(p.Products)
		p.ProductCount = len(d.Products)
		for _, prod := range d.Products {
			switch prod.Status {
			case "active":
				p.ActiveProducts++
			case "archived":
				p.ArchivedProducts++
			default:
				p.DraftProducts++
			}
		}
	case "/product":
		prod := findProduct(&d, r.URL.Query().Get("id"))
		if prod == nil {
			http.NotFound(w, r)
			return
		}
		p.Product = *prod
		p.Page = "product"
		p.Title = prod.Name
		if r.URL.Query().Get("edit") == "1" {
			p.Page = "product-form"
			p.Title = "Editar producto"
		}
	case "/product-new":
		p.Page = "product-form"
		p.Title = "Nuevo producto"
		p.From = r.URL.Query().Get("from")
		p.Product = Product{ID: newID(), Family: p.Family, Status: "draft", Unit: "sin definir", Form: "Sin definir", Antimold: "pending", Natamycin: "pending"}
		if from := r.URL.Query().Get("from"); from != "" {
			original := findProduct(&d, from)
			if original == nil {
				http.NotFound(w, r)
				return
			}
			p.Product = *original
			p.Product.ID = newID()
			p.Product.Revision = 0
			p.Product.Name = original.Name + " — nueva variante"
			p.Product.FormulaBase = ""
			p.Product.FormulaComponents = nil
			p.Product.FormulaComponentsSet = false
			p.Product.Code = ""
			p.Product.Variant = ""
			p.Product.Status = "draft"
			p.Product.Source = "Derivado de " + original.Name + "; revisar las características copiadas"
			p.Product.Pending = "Confirmar nombre y características de esta nueva variante. " + original.Pending
			p.Product.CreatedAt = ""
			p.Product.UpdatedAt = ""
		}
	case "/product-source":
		b, e := os.ReadFile(filepath.Join(s.store.dir, "productos-origen.png"))
		if e != nil {
			http.Error(w, "La imagen original no está disponible en esta carpeta de datos", 404)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(b)
		return
	}
	if p.Page == "product" || p.Page == "product-form" {
		prepareFormulaTable(&p, p.Page == "product-form")
	}
	s.render(w, p, 200)
}
func (s *Server) saveProduct(w http.ResponseWriter, r *http.Request, sess Session) {
	incoming := productFromForm(r.PostForm)
	rev, e := strconv.Atoi(r.PostForm.Get("revision"))
	if e != nil || rev < 0 || len(incoming.ID) > 64 || incoming.ID == "" {
		http.Error(w, "Formulario de producto inválido", 400)
		return
	}
	err := s.store.change(func(d *Database) error {
		old := findProduct(d, incoming.ID)
		if rev == 0 && old != nil {
			return nil
		} // Reenvío de la misma alta: no duplica el producto.
		if rev > 0 && (old == nil || old.Revision != rev) {
			return fmt.Errorf("El producto cambió en otra pestaña. Conservá tu texto y abrí la ficha actual antes de volver a guardar")
		}
		if rev == 0 && len(incoming.ID) != 32 {
			return fmt.Errorf("Identificador de alta inválido")
		}
		if old != nil {
			if _, present := r.PostForm["formula_base"]; !present {
				incoming.FormulaBase = old.FormulaBase
			}
		}
		if r.PostForm.Get("formula_table") == "yes" {
			rows, e := parseFormulaComponents(r.PostForm)
			if e != nil {
				return e
			}
			incoming.FormulaComponents = rows
			incoming.FormulaComponentsSet = true
		} else if old != nil {
			incoming.FormulaComponents = old.FormulaComponents
			incoming.FormulaComponentsSet = old.FormulaComponentsSet
		}
		if e := validateProduct(incoming, *d); e != nil {
			return e
		}
		now := time.Now().Format(time.RFC3339)
		incoming.Revision = rev + 1
		incoming.UpdatedAt = now
		action := "Producto creado"
		if old != nil {
			incoming.Source = old.Source
			incoming.CreatedAt = old.CreatedAt
			action = "Producto actualizado"
			before := *old
			after := incoming
			d.Audits = append(d.Audits, Audit{At: now, User: loginUser, Action: action, ProductID: incoming.ID, Detail: before.Name + " → " + incoming.Name + " · " + productStatus(before.Status) + " → " + productStatus(incoming.Status), BeforeProduct: &before, AfterProduct: &after})
			*old = incoming
		} else {
			incoming.Source = "Alta manual en Tecnolac Gestión"
			incoming.CreatedAt = now
			if from := r.PostForm.Get("from"); from != "" {
				if original := findProduct(d, from); original != nil {
					incoming.Source = "Derivado de " + original.Name
				}
			}
			d.Products = append(d.Products, incoming)
			d.Audits = append(d.Audits, Audit{At: now, User: loginUser, Action: action, ProductID: incoming.ID, Detail: incoming.Name + " · " + incoming.Family + " · " + productStatus(incoming.Status)})
		}
		return nil
	})
	if err != nil {
		incoming.Revision = rev
		p := Page{Page: "product-form", Title: "Revisar producto", Product: incoming, Error: err.Error(), CSRF: sess.CSRF, Families: productFamilies(s.store.snapshot().Products), From: r.PostForm.Get("from")}
		if r.PostForm.Get("formula_table") == "yes" {
			p.FormulaRows = formulaRowsFromForm(r.PostForm)
		}
		prepareFormulaTable(&p, true)
		s.render(w, p, 400)
		return
	}
	http.Redirect(w, r, "/product?id="+url.QueryEscape(incoming.ID)+"&message="+url.QueryEscape("Producto guardado"), 303)
}
