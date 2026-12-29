package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var samplePDF = []byte("%PDF-1.7\n1 0 obj << /Type /Catalog >> endobj\n%%EOF\n")

func uploadPDF(s *Server, id string, b []byte, auth, csrf bool) *httptest.ResponseRecorder {
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	m.WriteField("id", id)
	m.WriteField("title", "Certificado de prueba")
	m.WriteField("category", "certificate")
	m.WriteField("product_id", "seed-tecnoplast")
	if csrf {
		m.WriteField("csrf", "valid-csrf")
	}
	file, _ := m.CreateFormFile("pdf", "Prueba.pdf")
	file.Write(b)
	m.Close()
	r := httptest.NewRequest("POST", "/document-upload", &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	if auth {
		r.AddCookie(&http.Cookie{Name: "tecnolac_session", Value: "valid-session"})
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func documentForm(d Document) url.Values {
	return url.Values{"id": {d.ID}, "revision": {itoa(d.Revision)}, "csrf": {"valid-csrf"}, "title": {d.Title}, "category": {d.Category}, "product_id": {d.ProductID}, "subject": {d.Subject}, "number": {d.Number}, "issue_date": {d.IssueDate}, "expiry_date": {d.ExpiryDate}, "notes": {d.Notes}}
}
func TestPDFUploadPersistenceAndDownload(t *testing.T) {
	s, dir := testServer(t)
	before := s.store.snapshot()
	id := strings.Repeat("a", 32)
	for i := 0; i < 2; i++ {
		w := uploadPDF(s, id, samplePDF, true, true)
		if w.Code != 303 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	d := s.store.snapshot()
	if len(d.Documents) != 1 || d.Documents[0].StorageName != id+".pdf" || len(d.Audits) != 1 {
		t.Fatal("duplicate or invalid upload")
	}
	b, e := os.ReadFile(filepath.Join(dir, "documentos", id+".pdf"))
	if e != nil || !bytes.Equal(b, samplePDF) {
		t.Fatal("PDF changed", e)
	}
	w := req(s, "GET", "/document-file?id="+id, nil, true)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || !bytes.Equal(w.Body.Bytes(), samplePDF) {
		t.Fatal("preview incorrect")
	}
	w = req(s, "GET", "/document-file?id="+id+"&download=1", nil, true)
	if !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("download is not attachment")
	}
	loaded, e := openStore(dir)
	if e != nil || len(loaded.db.Documents) != 1 {
		t.Fatal("restart lost docs", e)
	}
	a, _ := json.Marshal(before.Accounts)
	after, _ := json.Marshal(d.Accounts)
	if string(a) != string(after) {
		t.Fatal("accounts changed")
	}
	a, _ = json.Marshal(before.Movements)
	after, _ = json.Marshal(d.Movements)
	if string(a) != string(after) {
		t.Fatal("ledger changed")
	}
}
func TestDocumentMetadataConflictArchiveAndBackup(t *testing.T) {
	s, dir := testServer(t)
	id := strings.Repeat("b", 32)
	uploadPDF(s, id, samplePDF, true, true)
	doc := s.store.snapshot().Documents[0]
	v := documentForm(doc)
	v.Set("title", "Título corregido")
	v.Set("issue_date", "2025-01-01")
	v.Set("expiry_date", "2030-01-01")
	v.Set("reviewed", "yes")
	v.Set("storage_name", "../../outside.pdf")
	if w := req(s, "POST", "/document-save", v, true); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	d := s.store.snapshot()
	if !d.Documents[0].Reviewed || d.Documents[0].StorageName != id+".pdf" {
		t.Fatal("metadata lost or file path changed")
	}
	v.Set("notes", "Mi texto en otra pestaña")
	w := req(s, "POST", "/document-save", v, true)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "Mi texto en otra pestaña") {
		t.Fatal("conflict lost draft")
	}
	state := url.Values{"csrf": {"valid-csrf"}, "id": {id}, "revision": {"2"}, "archived": {"yes"}}
	if w = req(s, "POST", "/document-archive", state, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	d = s.store.snapshot()
	if !d.Documents[0].Archived {
		t.Fatal("archive failed")
	}
	if _, e := os.Stat(filepath.Join(dir, "documentos", id+".pdf")); e != nil {
		t.Fatal("archive deleted PDF")
	}
	w = req(s, "GET", "/documents-backup", nil, true)
	z, e := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if e != nil || len(z.File) != 2 {
		t.Fatal("invalid ZIP", e)
	}
	found := false
	for _, file := range z.File {
		if file.Name == "documentos/"+id+".pdf" {
			r, _ := file.Open()
			b, _ := io.ReadAll(r)
			r.Close()
			if !bytes.Equal(b, samplePDF) {
				t.Fatal("ZIP PDF changed")
			}
			found = true
		}
	}
	if !found {
		t.Fatal("archived PDF omitted from ZIP")
	}
	state.Set("revision", "3")
	state.Set("archived", "no")
	if w = req(s, "POST", "/document-archive", state, true); w.Code != 303 || s.store.snapshot().Documents[0].Archived {
		t.Fatal("restore failed")
	}
}
func TestPDFValidationAuthAndRollback(t *testing.T) {
	s, dir := testServer(t)
	id := strings.Repeat("c", 32)
	if w := uploadPDF(s, id, []byte("not a PDF"), true, true); w.Code != 400 {
		t.Fatal("non-PDF accepted")
	}
	if w := uploadPDF(s, "../invalid", samplePDF, true, true); w.Code != 400 {
		t.Fatal("path traversal accepted")
	}
	if w := uploadPDF(s, id, samplePDF, false, true); w.Code != 303 {
		t.Fatal("anonymous upload accepted")
	}
	if w := uploadPDF(s, id, samplePDF, true, false); w.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	uploadPDF(s, id, samplePDF, true, true)
	if w := uploadPDF(s, strings.Repeat("d", 32), samplePDF, true, true); w.Code != 400 || len(s.store.snapshot().Documents) != 1 {
		t.Fatal("duplicate content accepted")
	}
	for _, route := range []string{"/documents", "/document-new", "/document?id=" + id, "/document-file?id=" + id, "/documents-backup"} {
		if w := req(s, "GET", route, nil, false); w.Code != 303 {
			t.Fatal("anonymous access", route)
		}
		if w := req(s, "GET", route, nil, true); w.Code != 200 {
			t.Fatal("render failed", route, w.Code, w.Body.String())
		}
	}
	s2, dir2 := testServer(t)
	os.WriteFile(filepath.Join(dir2, "backups"), []byte("blocked"), 0600)
	if w := uploadPDF(s2, strings.Repeat("e", 32), samplePDF, true, true); w.Code == 303 {
		t.Fatal("failed transaction reported success")
	}
	files, _ := filepath.Glob(filepath.Join(dir2, "documentos", "*.pdf"))
	if len(files) != 0 || len(s2.store.snapshot().Documents) != 0 {
		t.Fatal("failed save left PDF or metadata")
	}
	os.Remove(filepath.Join(dir, "documentos", id+".pdf"))
	if w := req(s, "GET", "/documents-backup", nil, true); w.Code != 409 {
		t.Fatal("missing PDF silently omitted")
	}
	if w := req(s, "GET", "/document-file?id="+id, nil, true); w.Code != 404 {
		t.Fatal("missing PDF not 404")
	}
}
func TestDocumentSeedAndDates(t *testing.T) {
	s, dir := testServer(t)
	id := strings.Repeat("f", 32)
	seed := []Document{{ID: id, Title: "Inicial", StorageName: id + ".pdf", SHA: "seed-hash", OriginalName: "Inicial.pdf", Category: "certificate", Revision: 1}}
	b, _ := json.Marshal(seed)
	os.WriteFile(filepath.Join(dir, "documentos-iniciales.json"), b, 0600)
	loaded, e := openStore(dir)
	if e != nil || len(loaded.db.Documents) != 1 || !loaded.db.DocumentsSeeded {
		t.Fatal("document migration failed", e)
	}
	s.store = loaded
	v := documentForm(loaded.db.Documents[0])
	v.Set("title", "Conservar edición")
	if w := req(s, "POST", "/document-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	again, e := openStore(dir)
	if e != nil || len(again.db.Documents) != 1 || again.db.Documents[0].Title != "Conservar edición" {
		t.Fatal("seed overwrote edits", e)
	}
	if dueStatus("") != "Sin vencimiento cargado" || dueStatus("2000-01-01") != "Fecha de vencimiento pasada" {
		t.Fatal("due state incorrect")
	}
	doc := again.db.Documents[0]
	doc.IssueDate = "2030-01-01"
	doc.ExpiryDate = "2025-01-01"
	if e = validateDocument(doc, again.db); e == nil {
		t.Fatal("invalid date range accepted")
	}
}
func TestPDFSizeLimit(t *testing.T) {
	s, _ := testServer(t)
	large := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte(" "), maxPDFSize)...)
	large = append(large, []byte("%%EOF")...)
	if w := uploadPDF(s, strings.Repeat("1", 32), large, true, true); w.Code != 400 || len(s.store.snapshot().Documents) != 0 {
		t.Fatal("oversized PDF accepted")
	}
}
