package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFormulaDemoIsDevelopmentOnlyAndReadOnly(t *testing.T) {
	s, _ := testServer(t)
	before, _ := json.Marshal(s.store.snapshot())
	t.Setenv("TECNOLAC_ENV", "development")
	for _, path := range []string{"/formula-demo", "/formula-demo?batch=1000&version=2", "/formula-demo?product=seed-tecnoplast&batch=50&version=1"} {
		w := req(s, "GET", path, nil, true)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Esta pantalla no guarda cambios.") {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	w := req(s, "GET", "/formula-demo?batch=1000", nil, true)
	if !strings.Contains(w.Body.String(), "700 kg") || !strings.Contains(w.Body.String(), "190 kg") {
		t.Fatal("batch did not scale")
	}
	after, _ := json.Marshal(s.store.snapshot())
	if string(before) != string(after) {
		t.Fatal("demo changed records")
	}
	if w := req(s, "GET", "/formula-demo?batch=-1", nil, true); w.Code != 400 {
		t.Fatal("invalid batch accepted")
	}
	if w := req(s, "GET", "/formula-demo", nil, false); w.Code != 303 {
		t.Fatal("demo not authenticated")
	}
	t.Setenv("TECNOLAC_ENV", "production")
	if w := req(s, "GET", "/formula-demo", nil, true); w.Code != 404 {
		t.Fatal("mockup exposed in production")
	}
	w = req(s, "GET", "/products", nil, true)
	if strings.Contains(w.Body.String(), "Fórmulas · Demo") {
		t.Fatal("demo navigation exposed in production")
	}
}
