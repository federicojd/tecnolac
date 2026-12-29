package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func renewalUpload(s *Server, parent Document, id, expiry, body string) *httptest.ResponseRecorder {
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	fields := map[string]string{"id": id, "csrf": "valid-csrf", "renewal_of": parent.ID, "parent_revision": itoa(parent.Revision), "title": "Certificado renovado", "category": "certificate", "issue_date": "2030-01-01", "expiry_date": expiry}
	for k, v := range fields {
		m.WriteField(k, v)
	}
	f, _ := m.CreateFormFile("pdf", "Renovado.pdf")
	f.Write([]byte(body))
	m.Close()
	r := httptest.NewRequest("POST", "/document-upload", &b)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: "tecnolac_session", Value: "valid-session"})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}
func TestCertificateRenewalHistoryAndPersistence(t *testing.T) {
	s, dir := testServer(t)
	oldID := strings.Repeat("a", 32)
	newID := strings.Repeat("b", 32)
	if w := uploadPDF(s, oldID, samplePDF, true, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	old := s.store.snapshot().Documents[0]
	v := documentForm(old)
	v.Set("category", "certificate")
	v.Set("expiry_date", "2029-01-01")
	if w := req(s, "POST", "/document-save", v, true); w.Code != 303 {
		t.Fatal(w.Body.String())
	}
	old = s.store.snapshot().Documents[0]
	if w := req(s, "GET", "/document-renew?id="+oldID, nil, true); w.Code != 200 || !strings.Contains(w.Body.String(), "parent_revision") {
		t.Fatal("renewal form missing")
	}
	pdf := "%PDF-1.7\nrenewed\n%%EOF\n"
	if w := renewalUpload(s, old, newID, "2035-01-01", pdf); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := renewalUpload(s, old, strings.Repeat("c", 32), "2036-01-01", "%PDF-1.7\nsecond competing renewal\n%%EOF\n"); w.Code != 400 {
		t.Fatal("stale concurrent renewal accepted")
	}
	// Replay is idempotent and must not append another version.
	renewalUpload(s, old, newID, "2035-01-01", pdf)
	d := s.store.snapshot()
	a := findDocument(&d, oldID)
	b := findDocument(&d, newID)
	if len(d.Documents) != 2 || !a.Archived || a.SupersededBy != newID || b.PreviousID != oldID || b.Archived {
		t.Fatal(d.Documents)
	}
	if w := req(s, "GET", "/document-file?id="+oldID, nil, true); !bytes.Equal(w.Body.Bytes(), samplePDF) {
		t.Fatal("previous PDF changed")
	}
	if w := req(s, "GET", "/document-file?id="+newID, nil, true); w.Body.String() != pdf {
		t.Fatal("new PDF changed")
	}
	if history := documentHistory(d.Documents, oldID); len(history) != 2 || history[0].ID != newID {
		t.Fatal(history)
	}
	if w := req(s, "GET", "/document?id="+newID, nil, true); !strings.Contains(w.Body.String(), "Historial de renovaciones") {
		t.Fatal("history missing")
	}
	if w := req(s, "POST", "/document-archive", mapValues("id", oldID, "revision", itoa(a.Revision), "archived", "no"), true); w.Code != 400 {
		t.Fatal("historical version restored")
	}
	s.store.sql.Close()
	loaded, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer loaded.sql.Close()
	d = loaded.snapshot()
	if len(documentHistory(d.Documents, newID)) != 2 {
		t.Fatal("history lost on restart")
	}
}
func mapValues(items ...string) url.Values {
	v := url.Values{"csrf": {"valid-csrf"}}
	for i := 0; i < len(items); i += 2 {
		v[items[i]] = []string{items[i+1]}
	}
	return v
}

func TestFailedRenewalPreservesPrevious(t *testing.T) {
	s, dir := testServer(t)
	id := strings.Repeat("a", 32)
	uploadPDF(s, id, samplePDF, true, true)
	old := s.store.snapshot().Documents[0]
	v := documentForm(old)
	v.Set("category", "certificate")
	req(s, "POST", "/document-save", v, true)
	old = s.store.snapshot().Documents[0]
	next := strings.Repeat("b", 32)
	if w := renewalUpload(s, old, next, "2035-01-01", "not a PDF"); w.Code != 400 {
		t.Fatal("bad PDF accepted")
	}
	// Force an SQL transaction failure after writing the binary file.
	if _, e := s.store.sql.Exec("CREATE TRIGGER reject_document BEFORE INSERT ON documents BEGIN SELECT RAISE(ABORT, 'test failure'); END"); e != nil {
		t.Fatal(e)
	}
	if w := renewalUpload(s, old, next, "2035-01-01", "%PDF-1.7\nrenewed\n%%EOF\n"); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	d := s.store.snapshot()
	if len(d.Documents) != 1 || d.Documents[0].Archived || d.Documents[0].SupersededBy != "" {
		t.Fatal("failed renewal changed previous")
	}
	if _, e := os.Stat(filepath.Join(dir, "documentos", next+".pdf")); !os.IsNotExist(e) {
		t.Fatal("orphaned binary")
	}
	var raw string
	if e := s.store.sql.QueryRow("SELECT payload FROM documents WHERE id=?", id).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var persisted Document
	json.Unmarshal([]byte(raw), &persisted)
	if persisted.Archived || persisted.SupersededBy != "" {
		t.Fatal("SQL transaction partially committed")
	}
}
