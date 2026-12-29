package main

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func jsonPost(a *App, v url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/save", strings.NewReader(v.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	w := httptest.NewRecorder()
	a.serve(w, r)
	return w
}
func TestAutosaveRepeatedWritesWithOriginalSchema(t *testing.T) {
	a := setup(t)
	p := "01 - Areas/Prueba.md"
	a.root.MkdirAll("01 - Areas", 0755)
	source := "# Prueba\n\nRespuesta: \n\n## Tabla\n\n| Tarea | Quién |\n|---|---|\n| | |\n"
	a.root.WriteFile(p, []byte(source), 0600)
	v := visualValues(a, source)
	v.Set("visual_source", source)
	v.Set("p", p)
	v.Set("mode", "visual")
	v.Set("token", a.token)
	v.Set("revision", digest([]byte(source)))
	bs := a.visual(source, nil)
	var field, cell string
	for _, b := range bs {
		if b.Kind == "field" {
			field = b.Key
		}
		if b.Kind == "table" {
			cell = b.Rows[2].Cells[0].Key
		}
	}
	v.Set(field, "Primer texto\nCliente: un dato con dos puntos")
	v.Set(cell, "Fila agregada")
	for _, answer := range []string{"Primer texto\nCliente: un dato con dos puntos", "Segundo texto\n# Encabezado dentro de respuesta"} {
		v.Set(field, answer)
		w := jsonPost(a, v)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		var result map[string]string
		if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil {
			t.Fatal(e)
		}
		b, _ := a.root.ReadFile(p)
		if result["revision"] != digest(b) || !strings.Contains(string(b), answer) || !strings.Contains(string(b), "Fila agregada") {
			t.Fatal("invalid autosave", string(b))
		}
		v.Set("revision", result["revision"])
	}
	count := len(a.versions(p))
	w := jsonPost(a, v)
	if w.Code != 200 || len(a.versions(p)) != count {
		t.Fatal("no-op generated history")
	}
	v.Set("revision", digest([]byte(source)))
	v.Set(field, "Conflicto")
	if w = jsonPost(a, v); w.Code != 409 {
		t.Fatal("conflicting autosave allowed")
	}
}
