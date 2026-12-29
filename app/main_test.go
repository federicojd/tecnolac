package main

import (
	"html/template"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func setup(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	r, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { r.Close() })
	if e = r.WriteFile("Inicio.md", []byte("# Inicio\n\n[[Otra|Ir a otra]]\n\n<script>alert(1)</script>"), 0600); e != nil {
		t.Fatal(e)
	}
	r.WriteFile("Otra.md", []byte("# Otra"), 0600)
	return &App{root: r, token: "test-session-token-123456", tmpl: template.Must(template.New("page").Parse(page))}
}
func post(a *App, p string, v url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", p, strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.serve(w, r)
	return w
}
func TestReadAndWikiLinks(t *testing.T) {
	a := setup(t)
	w := httptest.NewRecorder()
	a.serve(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "/note?p=Otra.md") || strings.Contains(w.Body.String(), "<script>") {
		t.Fatalf("invalid rendering: %d %s", w.Code, w.Body.String())
	}
}
func TestSaveHistoryAndConflict(t *testing.T) {
	a := setup(t)
	old, _ := a.root.ReadFile("Inicio.md")
	v := url.Values{"p": {"Inicio.md"}, "content": {"# Actualizada"}, "revision": {digest(old)}, "token": {a.token}}
	w := post(a, "/save", v)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	b, _ := a.root.ReadFile("Inicio.md")
	if string(b) != "# Actualizada" {
		t.Fatal("not saved")
	}
	vs := a.versions("Inicio.md")
	if len(vs) != 1 {
		t.Fatal("missing history")
	}
	previous, e := a.root.ReadFile(".history/" + digest([]byte("Inicio.md")) + "/" + vs[0].ID)
	if e != nil || string(previous) != string(old) {
		t.Fatal("invalid history")
	}
	if w = post(a, "/save", v); w.Code != 409 {
		t.Fatal("stale overwrite allowed")
	}
	r := httptest.NewRecorder()
	a.serve(r, httptest.NewRequest("GET", "/note?p=Inicio.md&version="+vs[0].ID, nil))
	if r.Code != 200 || !strings.Contains(r.Body.String(), "Versión anterior cargada") {
		t.Fatal("history not accessible")
	}
}
func TestRejectInvalidWrites(t *testing.T) {
	a := setup(t)
	for _, p := range []string{"../outside.md", "/tmp/outside.md", ".history/foo.md", "foo/../bar.md"} {
		w := post(a, "/new", url.Values{"p": {p}, "token": {a.token}})
		if w.Code != 400 {
			t.Fatal(p, w.Code)
		}
	}
	w := post(a, "/save", url.Values{"p": {"Inicio.md"}, "content": {"oops"}})
	if w.Code != 403 {
		t.Fatal("missing token accepted")
	}
}
func TestCreateTemplateAndSearch(t *testing.T) {
	a := setup(t)
	a.root.MkdirAll("Plantillas", 0755)
	a.root.WriteFile("Plantillas/Base.md", []byte("# Proceso especial"), 0600)
	v := url.Values{"p": {"02 - Procesos/Prueba.md"}, "template": {"Plantillas/Base.md"}, "token": {a.token}}
	if w := post(a, "/new", v); w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	b, _ := a.root.ReadFile(v.Get("p"))
	if string(b) != "# Proceso especial" {
		t.Fatal("template not applied")
	}
	if w := post(a, "/new", v); w.Code != 409 {
		t.Fatal("existing document overwritten")
	}
	w := httptest.NewRecorder()
	a.serve(w, httptest.NewRequest("GET", "/?q=especial", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Prueba") {
		t.Fatal("search failed")
	}
}
