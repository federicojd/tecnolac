package main

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func visualValues(a *App, s string) url.Values {
	bs := a.visual(s, nil)
	v := url.Values{"visual_count": {strconv.Itoa(len(bs))}}
	for _, b := range bs {
		switch b.Kind {
		case "field":
			v.Set(b.Key, b.Value)
		case "check":
			if b.Checked {
				v.Set(b.Key, "on")
			}
		case "table":
			for _, r := range b.Rows {
				for _, c := range r.Cells {
					v.Set(c.Key, c.Value)
				}
			}
		}
	}
	return v
}
func TestVisualPreservesExistingQuestionnaires(t *testing.T) {
	a := setup(t)
	files, e := filepath.Glob("../Tecnolac - Administracion/01 - Areas/*.md")
	if e != nil || len(files) != 12 {
		t.Fatal("expected 12 questionnaire fixtures")
	}
	for _, p := range files {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		out, e := a.applyVisual(string(b), visualValues(a, string(b)))
		if e != nil || out != string(b) {
			t.Fatalf("document changed without edits: %s %v", p, e)
		}
	}
}
func TestVisualSaveAndHistory(t *testing.T) {
	a := setup(t)
	s := "# Área\n\nEstado: Sin relevar\n\n### 1. Pregunta\n\nRespuesta: Anterior\n\nEjemplo o evidencia revisada: \n\n## Tareas\n\n| Tarea | Quién |\n|---|---|\n| | |\n\n- [ ] Revisar\n"
	p := "01 - Areas/Prueba.md"
	a.root.MkdirAll("01 - Areas", 0755)
	a.root.WriteFile(p, []byte(s), 0600)
	v := visualValues(a, s)
	bs := a.visual(s, nil)
	for _, b := range bs {
		if b.Label == "Respuesta" {
			v.Set(b.Key, "Nueva respuesta\ncon dos líneas")
		}
		if b.Kind == "table" {
			v.Set(b.Rows[0].Cells[0].Key, "Cobros | pagos")
			v.Set(b.Rows[1].Cells[1].Key, "Ana")
		}
		if b.Kind == "check" {
			v.Set(b.Key, "on")
		}
	}
	v.Set("p", p)
	v.Set("mode", "visual")
	v.Set("token", a.token)
	v.Set("revision", digest([]byte(s)))
	w := post(a, "/save", v)
	if w.Code != 303 {
		t.Fatal(w.Code, w.Body.String())
	}
	out, _ := a.root.ReadFile(p)
	for _, want := range []string{"Respuesta: Nueva respuesta\ncon dos líneas", "Cobros &#124; pagos", "Ana", "- [x] Revisar"} {
		if !strings.Contains(string(out), want) {
			t.Fatal("missing", want, string(out))
		}
	}
	if len(a.versions(p)) != 1 {
		t.Fatal("missing history")
	}
	w = httptest.NewRecorder()
	a.serve(w, httptest.NewRequest("GET", "/note?p="+url.QueryEscape(p)+"&edit=1", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "visual_count") || strings.Contains(w.Body.String(), `id="content"`) {
		t.Fatal("visual form not rendered", w.Body.String())
	}
	if w = post(a, "/save", v); w.Code != 409 {
		t.Fatal("stale visual overwrite allowed")
	}
}
func TestVisualRejectsIncompleteForm(t *testing.T) {
	a := setup(t)
	s := "Respuesta: Mi respuesta\n"
	v := visualValues(a, s)
	v.Del("v0")
	if _, e := a.applyVisual(s, v); e == nil {
		t.Fatal("missing field accepted")
	}
}

func TestInlineDefaultAndReadMode(t *testing.T) {
	a := setup(t)
	p := "01 - Areas/Prueba.md"
	a.root.MkdirAll("01 - Areas", 0755)
	a.root.WriteFile(p, []byte("# Prueba\n\nRespuesta: Hola\n"), 0600)
	for _, tc := range []struct {
		query  string
		inline bool
	}{{"", true}, {"&mode=read", false}, {"&edit=1&mode=markdown", false}} {
		w := httptest.NewRecorder()
		a.serve(w, httptest.NewRequest("GET", "/note?p="+url.QueryEscape(p)+tc.query, nil))
		if w.Code != 200 {
			t.Fatal(w.Code)
		}
		if strings.Contains(w.Body.String(), "data-inline-editor") != tc.inline {
			t.Fatal("unexpected editor mode", tc.query)
		}
	}
	w := httptest.NewRecorder()
	a.serve(w, httptest.NewRequest("GET", "/editor.js", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "beforeunload") {
		t.Fatal("missing editor script")
	}
}
