package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxPDFSize = 20 << 20

type Document struct {
	PreviousID      string `json:"previous_id,omitempty"`
	SupersededBy    string `json:"superseded_by,omitempty"`
	RenewalRevision int    `json:"-"`
	ID              string `json:"id"`
	Title           string `json:"title"`
	OriginalName    string `json:"original_name"`
	StorageName     string `json:"storage_name"`
	SHA             string `json:"sha256"`
	Size            int64  `json:"size"`
	Category        string `json:"category"`
	ProductID       string `json:"product_id"`
	Subject         string `json:"subject"`
	Number          string `json:"number"`
	IssueDate       string `json:"issue_date"`
	ExpiryDate      string `json:"expiry_date"`
	Notes           string `json:"notes"`
	Source          string `json:"source"`
	Reviewed        bool   `json:"reviewed"`
	Archived        bool   `json:"archived"`
	Revision        int    `json:"revision"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}
type DocumentRow struct {
	Document
	ProductName, Due string
	Missing          bool
}
type DocumentCategory struct{ Value, Label string }

func categories() []DocumentCategory {
	return []DocumentCategory{{"certificate", "Certificados"}, {"technical", "Fichas técnicas"}, {"safety", "Seguridad"}, {"commercial", "Comercial"}, {"administrative", "Administración"}, {"other", "Otros"}}
}
func categoryLabel(value string) string {
	for _, c := range categories() {
		if c.Value == value {
			return c.Label
		}
	}
	return "Otros"
}
func fileSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.0f KB", float64(n)/1024)
}
func validDocumentID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, e := hex.DecodeString(id)
	return e == nil
}
func findDocument(d *Database, id string) *Document {
	for i := range d.Documents {
		if d.Documents[i].ID == id {
			return &d.Documents[i]
		}
	}
	return nil
}
func seedDocuments(s *Store) error {
	if s.db.DocumentsSeeded {
		return nil
	}
	b, e := os.ReadFile(filepath.Join(s.dir, "documentos-iniciales.json"))
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var seeds []Document
	if e = json.Unmarshal(b, &seeds); e != nil {
		return e
	}
	for _, doc := range seeds {
		if !validDocumentID(doc.ID) || doc.StorageName != doc.ID+".pdf" {
			return fmt.Errorf("Identificador de documento inicial inválido")
		}
		exists := false
		for _, old := range s.db.Documents {
			if old.ID == doc.ID || old.SHA == doc.SHA {
				exists = true
				break
			}
		}
		if !exists {
			s.db.Documents = append(s.db.Documents, doc)
		}
	}
	s.db.DocumentsSeeded = true
	return nil
}
func (s *Server) openPDF(doc Document) (*os.File, error) {
	if !validDocumentID(doc.ID) || doc.StorageName != doc.ID+".pdf" {
		return nil, fmt.Errorf("Referencia de archivo inválida")
	}
	root, e := os.OpenRoot(filepath.Join(s.store.dir, "documentos"))
	if e != nil {
		return nil, e
	}
	defer root.Close()
	return root.Open(doc.StorageName)
}
func dueStatus(date string) string {
	if date == "" {
		return "Sin vencimiento cargado"
	}
	now := time.Now()
	today, _ := time.Parse("2006-01-02", now.Format("2006-01-02"))
	expiry, e := time.Parse("2006-01-02", date)
	if e != nil {
		return "Revisar fecha"
	}
	if expiry.Before(today) {
		return "Fecha de vencimiento pasada"
	}
	if !expiry.After(today.AddDate(0, 0, 30)) {
		return "Vence en los próximos 30 días"
	}
	return "Vencimiento a futuro"
}
func documentFromForm(f url.Values) Document {
	return Document{ID: f.Get("id"), Title: strings.TrimSpace(f.Get("title")), Category: f.Get("category"), ProductID: f.Get("product_id"), Subject: strings.TrimSpace(f.Get("subject")), Number: strings.TrimSpace(f.Get("number")), IssueDate: f.Get("issue_date"), ExpiryDate: f.Get("expiry_date"), Notes: strings.TrimSpace(f.Get("notes")), PreviousID: f.Get("renewal_of"), Reviewed: f.Get("reviewed") == "yes"}
}
func validateDocument(doc Document, d Database) error {
	if doc.Title == "" || len(doc.Title) > 250 {
		return fmt.Errorf("Completá un título de hasta 250 caracteres")
	}
	valid := false
	for _, category := range categories() {
		if doc.Category == category.Value {
			valid = true
		}
	}
	if !valid {
		return fmt.Errorf("Seleccioná una categoría válida")
	}
	if doc.ProductID != "" && findProduct(&d, doc.ProductID) == nil {
		return fmt.Errorf("El producto vinculado no existe")
	}
	if len(doc.Subject) > 250 || len(doc.Number) > 200 || len(doc.Notes) > 5000 {
		return fmt.Errorf("Revisá la extensión de los datos del documento")
	}
	for _, value := range []string{doc.IssueDate, doc.ExpiryDate} {
		if value != "" {
			date, e := time.Parse("2006-01-02", value)
			if e != nil || date.Year() < 1900 {
				return fmt.Errorf("Revisá las fechas del documento")
			}
		}
	}
	if doc.IssueDate != "" && doc.ExpiryDate != "" && doc.ExpiryDate < doc.IssueDate {
		return fmt.Errorf("El vencimiento no puede ser anterior a la emisión")
	}
	return nil
}
func (s *Server) documentPage(w http.ResponseWriter, r *http.Request, sess Session, d Database) {
	p := Page{CSRF: sess.CSRF, Message: r.URL.Query().Get("message"), Query: strings.TrimSpace(r.URL.Query().Get("q")), SelectedProduct: r.URL.Query().Get("product"), DocumentCategory: r.URL.Query().Get("category"), DocumentState: r.URL.Query().Get("state"), DocumentDueFilter: r.URL.Query().Get("due"), Categories: categories(), Products: append([]Product{}, d.Products...)}
	sort.Slice(p.Products, func(i, j int) bool { return p.Products[i].Name < p.Products[j].Name })
	switch r.URL.Path {
	case "/documents":
		p.Page = "documents"
		p.Title = "Archivos"
		p.DocumentCount = len(d.Documents)
		for _, doc := range d.Documents {
			due := dueStatus(doc.ExpiryDate)
			if doc.Archived {
				p.ArchivedDocuments++
			} else {
				if !doc.Reviewed {
					p.PendingDocuments++
				}
				if due == "Fecha de vencimiento pasada" || due == "Vence en los próximos 30 días" {
					p.DueDocuments++
				}
			}
			if p.DocumentState == "archived" && !doc.Archived || p.DocumentState != "all" && p.DocumentState != "archived" && doc.Archived {
				continue
			}
			if p.DocumentCategory != "" && doc.Category != p.DocumentCategory || p.SelectedProduct != "" && doc.ProductID != p.SelectedProduct {
				continue
			}
			if p.DocumentDueFilter == "pending" && doc.Reviewed || p.DocumentDueFilter == "attention" && due != "Fecha de vencimiento pasada" && due != "Vence en los próximos 30 días" {
				continue
			}
			row := DocumentRow{Document: doc, Due: due}
			if product := findProduct(&d, doc.ProductID); product != nil {
				row.ProductName = product.Name
			}
			if p.Query != "" && !contains(doc.Title+" "+doc.OriginalName+" "+doc.Subject+" "+doc.Number+" "+doc.Notes+" "+row.ProductName, p.Query) {
				continue
			}
			file, e := s.openPDF(doc)
			row.Missing = e != nil
			if e == nil {
				file.Close()
			}
			p.Documents = append(p.Documents, row)
		}
		sort.Slice(p.Documents, func(i, j int) bool {
			return strings.ToLower(p.Documents[i].Title) < strings.ToLower(p.Documents[j].Title)
		})
		p.Count = len(p.Documents)
		p.PageNo, _ = strconv.Atoi(r.URL.Query().Get("page"))
		p.PageNo = max(1, p.PageNo)
		p.Pages = max(1, (p.Count+39)/40)
		p.PageNo = min(p.PageNo, p.Pages)
		start := (p.PageNo - 1) * 40
		p.Documents = p.Documents[start:min(start+40, p.Count)]
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(p.PageNo-1))
		if p.PageNo > 1 {
			p.Prev = "/documents?" + q.Encode()
		}
		q.Set("page", strconv.Itoa(p.PageNo+1))
		if p.PageNo < p.Pages {
			p.Next = "/documents?" + q.Encode()
		}
	case "/document-renew":
		old := findDocument(&d, r.URL.Query().Get("id"))
		if old == nil {
			http.NotFound(w, r)
			return
		}
		if old.Category != "certificate" || old.Archived || old.SupersededBy != "" {
			http.Error(w, "Sólo se puede renovar la versión activa de un certificado", 400)
			return
		}
		p.Page = "document-form"
		p.Title = "Renovar certificado"
		p.Document = *old
		p.Document.PreviousID = old.ID
		p.Document.ID = newID()
		p.Document.Revision = 0
		p.Document.RenewalRevision = old.Revision
		p.Document.IssueDate = ""
		p.Document.ExpiryDate = ""
		p.Document.Reviewed = false
	case "/document-new":
		p.Page = "document-form"
		p.Title = "Subir PDF"
		p.Document = Document{ID: newID(), Category: "other", ProductID: p.SelectedProduct}
	case "/document", "/document-file":
		doc := findDocument(&d, r.URL.Query().Get("id"))
		if doc == nil {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/document-file" {
			s.servePDF(w, r, *doc)
			return
		}
		p.Document = *doc
		p.DocumentHistory = documentHistory(d.Documents, doc.ID)
		p.DocumentDue = dueStatus(doc.ExpiryDate)
		p.Page = "document"
		p.Title = doc.Title
		if r.URL.Query().Get("edit") == "1" {
			if doc.SupersededBy != "" {
				http.Error(w, "Esta versión es histórica. Editá la versión actual del certificado.", 400)
				return
			}
			p.Page = "document-form"
			p.Title = "Editar archivo"
		}
		if product := findProduct(&d, doc.ProductID); product != nil {
			p.DocumentProductName = product.Name
		}
		file, e := s.openPDF(*doc)
		p.DocumentMissing = e != nil
		if e == nil {
			file.Close()
		}
	case "/documents-backup":
		s.documentsBackup(w, r, d)
		return
	}
	s.render(w, p, 200)
}
func (s *Server) servePDF(w http.ResponseWriter, r *http.Request, doc Document) {
	file, e := s.openPDF(doc)
	if e != nil {
		http.Error(w, "El PDF no está disponible. Revisá la carpeta de documentos o recuperalo desde un respaldo.", 404)
		return
	}
	defer file.Close()
	info, e := file.Stat()
	if e != nil {
		http.Error(w, "No se pudo leer el PDF", 500)
		return
	}
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": doc.OriginalName}))
	http.ServeContent(w, r, doc.OriginalName, info.ModTime(), file)
}
func (s *Server) documentError(w http.ResponseWriter, sess Session, incoming Document, rev int, err error) {
	incoming.Revision = rev
	s.render(w, Page{Page: "document-form", Title: "Revisar archivo", Document: incoming, CSRF: sess.CSRF, Products: s.store.snapshot().Products, Categories: categories(), Error: err.Error()}, 400)
}
func (s *Server) uploadDocument(w http.ResponseWriter, r *http.Request, sess Session) {
	incoming := documentFromForm(r.PostForm)
	incoming.RenewalRevision, _ = strconv.Atoi(r.PostForm.Get("parent_revision"))
	if !validDocumentID(incoming.ID) {
		http.Error(w, "Identificador de archivo inválido", 400)
		return
	}
	if old := findDocumentCopy(s.store.snapshot(), incoming.ID); old != nil {
		http.Redirect(w, r, "/document?id="+url.QueryEscape(old.ID), 303)
		return
	}
	file, header, e := r.FormFile("pdf")
	if e != nil {
		s.documentError(w, sess, incoming, 0, fmt.Errorf("Seleccioná un PDF de hasta 20 MB"))
		return
	}
	defer file.Close()
	b, e := io.ReadAll(io.LimitReader(file, maxPDFSize+1))
	if e != nil || len(b) > maxPDFSize {
		s.documentError(w, sess, incoming, 0, fmt.Errorf("El PDF no se pudo leer o supera los 20 MB"))
		return
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) || !bytes.Contains(b[max(0, len(b)-2048):], []byte("%%EOF")) {
		s.documentError(w, sess, incoming, 0, fmt.Errorf("El archivo no tiene una estructura PDF reconocible"))
		return
	}
	original := path.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	if !strings.EqualFold(path.Ext(original), ".pdf") || len(original) > 250 || strings.ContainsAny(original, "\r\n\x00") {
		s.documentError(w, sess, incoming, 0, fmt.Errorf("Usá un nombre de archivo PDF de hasta 250 caracteres"))
		return
	}
	if incoming.Title == "" {
		incoming.Title = strings.TrimSuffix(original, path.Ext(original))
	}
	sum := sha256.Sum256(b)
	incoming.SHA = hex.EncodeToString(sum[:])
	incoming.Size = int64(len(b))
	incoming.OriginalName = original
	incoming.StorageName = incoming.ID + ".pdf"
	incoming.Source = "Cargado en Tecnolac Gestión"
	incoming.Revision = 1
	incoming.CreatedAt = time.Now().Format(time.RFC3339)
	incoming.UpdatedAt = incoming.CreatedAt
	created := false
	e = s.store.change(func(d *Database) error {
		if findDocument(d, incoming.ID) != nil {
			return nil
		}
		if incoming.PreviousID != "" {
			old := findDocument(d, incoming.PreviousID)
			if old == nil || old.Category != "certificate" || old.Archived || old.SupersededBy != "" || old.Revision != incoming.RenewalRevision {
				return fmt.Errorf("El certificado cambió o ya fue renovado. Volvé a abrir su ficha antes de renovar")
			}
			if incoming.Category != "certificate" || incoming.IssueDate == "" || incoming.ExpiryDate == "" {
				return fmt.Errorf("La renovación debe ser un certificado e indicar emisión y vencimiento")
			}
			if old.ExpiryDate != "" && incoming.ExpiryDate <= old.ExpiryDate {
				return fmt.Errorf("El nuevo vencimiento debe ser posterior al anterior")
			}
		}
		for _, old := range d.Documents {
			if old.SHA == incoming.SHA {
				return fmt.Errorf("Este PDF ya está registrado como %s. Buscalo en Archivos, incluidos los archivados", old.Title)
			}
		}
		if e := validateDocument(incoming, *d); e != nil {
			return e
		}
		dir := filepath.Join(s.store.dir, "documentos")
		if e := os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		root, e := os.OpenRoot(dir)
		if e != nil {
			return e
		}
		defer root.Close()
		target, e := root.OpenFile(incoming.StorageName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		created = true
		if _, e = target.Write(b); e == nil {
			e = target.Sync()
		}
		closeErr := target.Close()
		if e == nil {
			e = closeErr
		}
		if e != nil {
			return e
		}
		if incoming.PreviousID != "" {
			old := findDocument(d, incoming.PreviousID)
			before := *old
			old.Archived = true
			old.SupersededBy = incoming.ID
			old.Revision++
			old.UpdatedAt = incoming.CreatedAt
			after := *old
			d.Audits = append(d.Audits, Audit{At: incoming.CreatedAt, User: loginUser, Action: "Certificado renovado: versión anterior conservada", DocumentID: old.ID, BeforeDocument: &before, AfterDocument: &after, Detail: incoming.ID})
		}
		d.Documents = append(d.Documents, incoming)
		after := incoming
		d.Audits = append(d.Audits, Audit{At: incoming.CreatedAt, User: loginUser, Action: "PDF cargado", DocumentID: incoming.ID, ProductID: incoming.ProductID, Detail: incoming.Title + " · " + incoming.OriginalName, AfterDocument: &after})
		return nil
	})
	if e != nil {
		if created {
			_ = os.Remove(filepath.Join(s.store.dir, "documentos", incoming.StorageName))
		}
		s.documentError(w, sess, incoming, 0, e)
		return
	}
	http.Redirect(w, r, "/document?id="+url.QueryEscape(incoming.ID)+"&message="+url.QueryEscape("PDF guardado"), 303)
}
func findDocumentCopy(d Database, id string) *Document { return findDocument(&d, id) }
func (s *Server) saveDocument(w http.ResponseWriter, r *http.Request, sess Session) {
	incoming := documentFromForm(r.PostForm)
	rev, e := strconv.Atoi(r.PostForm.Get("revision"))
	if e != nil || rev < 1 || !validDocumentID(incoming.ID) {
		http.Error(w, "Formulario de archivo inválido", 400)
		return
	}
	e = s.store.change(func(d *Database) error {
		old := findDocument(d, incoming.ID)
		if old == nil || old.Revision != rev {
			return fmt.Errorf("El archivo cambió en otra pestaña. Conservá tu texto y revisá la ficha actual")
		}
		if e := validateDocument(incoming, *d); e != nil {
			return e
		}
		if old.SupersededBy != "" {
			return fmt.Errorf("La versión histórica se conserva sin cambios. Editá la versión actual")
		}
		before := *old
		incoming.PreviousID = old.PreviousID
		incoming.SupersededBy = old.SupersededBy
		incoming.OriginalName = old.OriginalName
		incoming.StorageName = old.StorageName
		incoming.SHA = old.SHA
		incoming.Size = old.Size
		incoming.Source = old.Source
		incoming.Archived = old.Archived
		incoming.CreatedAt = old.CreatedAt
		incoming.UpdatedAt = time.Now().Format(time.RFC3339)
		incoming.Revision = old.Revision + 1
		*old = incoming
		after := incoming
		d.Audits = append(d.Audits, Audit{At: incoming.UpdatedAt, User: loginUser, Action: "Datos de archivo actualizados", DocumentID: incoming.ID, ProductID: incoming.ProductID, Detail: before.Title + " → " + incoming.Title, BeforeDocument: &before, AfterDocument: &after})
		return nil
	})
	if e != nil {
		s.documentError(w, sess, incoming, rev, e)
		return
	}
	http.Redirect(w, r, "/document?id="+url.QueryEscape(incoming.ID)+"&message="+url.QueryEscape("Datos del archivo guardados"), 303)
}
func (s *Server) archiveDocument(w http.ResponseWriter, r *http.Request, sess Session) {
	id := r.PostForm.Get("id")
	rev, _ := strconv.Atoi(r.PostForm.Get("revision"))
	state := r.PostForm.Get("archived")
	e := s.store.change(func(d *Database) error {
		old := findDocument(d, id)
		if old == nil || old.Revision != rev {
			return fmt.Errorf("La ficha cambió; volvé a abrirla")
		}
		if state != "yes" && state != "no" {
			return fmt.Errorf("Estado inválido")
		}
		if old.SupersededBy != "" && state == "no" {
			return fmt.Errorf("Una versión renovada permanece en el historial; usá la versión actual")
		}
		before := *old
		old.Archived = state == "yes"
		old.Revision++
		old.UpdatedAt = time.Now().Format(time.RFC3339)
		after := *old
		action := "Archivo archivado"
		if !old.Archived {
			action = "Archivo recuperado"
		}
		d.Audits = append(d.Audits, Audit{At: old.UpdatedAt, User: loginUser, Action: action, DocumentID: id, Detail: old.Title, BeforeDocument: &before, AfterDocument: &after})
		return nil
	})
	if e != nil {
		s.render(w, Page{Page: "error", Title: "No se cambió el archivo", Error: e.Error(), CSRF: sess.CSRF, Draft: r.PostForm}, 400)
		return
	}
	http.Redirect(w, r, "/document?id="+url.QueryEscape(id)+"&message="+url.QueryEscape("Estado actualizado. El PDF se conserva."), 303)
}
func (s *Server) documentsBackup(w http.ResponseWriter, r *http.Request, d Database) {
	files := make([]*os.File, 0, len(d.Documents))
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	for _, doc := range d.Documents {
		f, e := s.openPDF(doc)
		if e != nil {
			http.Error(w, "No se pudo completar el respaldo: falta el PDF "+doc.OriginalName, 409)
			return
		}
		files = append(files, f)
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="tecnolac-documentos-`+time.Now().Format("2006-01-02")+`.zip"`)
	z := zip.NewWriter(w)
	meta, _ := json.MarshalIndent(d.Documents, "", "  ")
	entry, e := z.Create("documentos.json")
	if e != nil {
		return
	}
	if _, e = entry.Write(meta); e != nil {
		return
	}
	for i, doc := range d.Documents {
		entry, e = z.Create("documentos/" + doc.StorageName)
		if e != nil {
			return
		}
		if _, e = io.Copy(entry, files[i]); e != nil {
			return
		}
	}
	_ = z.Close()
}

// certificateAlerts compares calendar dates in the server's local time zone.
type CertificateAlert struct {
	Document
	Status  string
	Expired bool
}

func certificateAlerts(documents []Document, now time.Time) ([]CertificateAlert, int, int) {
	today, _ := time.Parse("2006-01-02", now.Format("2006-01-02"))
	limit := today.AddDate(0, 0, 30)
	var alerts []CertificateAlert
	expired, expiring := 0, 0
	for _, doc := range documents {
		if doc.Archived || doc.SupersededBy != "" || doc.Category != "certificate" {
			continue
		}
		date, err := time.Parse("2006-01-02", doc.ExpiryDate)
		if err != nil || date.After(limit) {
			continue
		}
		a := CertificateAlert{Document: doc, Expired: date.Before(today)}
		if a.Expired {
			a.Status = "Vencido"
			expired++
		} else {
			expiring++
			days := int(date.Sub(today).Hours() / 24)
			switch days {
			case 0:
				a.Status = "Vence hoy"
			case 1:
				a.Status = "Vence mañana"
			default:
				a.Status = fmt.Sprintf("Vence en %d días", days)
			}
		}
		alerts = append(alerts, a)
	}
	sort.SliceStable(alerts, func(i, j int) bool {
		if alerts[i].ExpiryDate != alerts[j].ExpiryDate {
			return alerts[i].ExpiryDate < alerts[j].ExpiryDate
		}
		return alerts[i].Title < alerts[j].Title
	})
	return alerts, expired, expiring
}

// Walk both directions so a historical ficha also links to the latest version.
func documentHistory(docs []Document, id string) []Document {
	byID := map[string]Document{}
	for _, d := range docs {
		byID[d.ID] = d
	}
	seen := map[string]bool{}
	for {
		d, ok := byID[id]
		if !ok || d.PreviousID == "" || seen[id] {
			break
		}
		seen[id] = true
		id = d.PreviousID
	}
	var history []Document
	seen = map[string]bool{}
	for {
		d, ok := byID[id]
		if !ok || seen[id] {
			break
		}
		seen[id] = true
		history = append(history, d)
		if d.SupersededBy == "" {
			break
		}
		id = d.SupersededBy
	}
	if len(history) < 2 {
		return nil
	}
	for i, j := 0, len(history)-1; i < j; i, j = i+1, j-1 {
		history[i], history[j] = history[j], history[i]
	}
	return history
}
