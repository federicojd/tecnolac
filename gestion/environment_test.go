package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironmentGuards(t *testing.T) {
	t.Setenv("TECNOLAC_PASSWORD", "production-test-password")
	dir := t.TempDir()
	t.Setenv("TECNOLAC_ENV", "development")
	t.Setenv("TECNOLAC_PUBLIC_URL", "")
	if validateEnvironment(dir) == nil {
		t.Fatal("unmarked directory accepted")
	}
	os.WriteFile(filepath.Join(dir, ".tecnolac-environment"), []byte("production\n"), 0600)
	if validateEnvironment(dir) == nil {
		t.Fatal("development accepted production directory")
	}
	os.WriteFile(filepath.Join(dir, ".tecnolac-environment"), []byte("development\n"), 0600)
	if e := validateEnvironment(dir); e != nil {
		t.Fatal(e)
	}
	t.Setenv("TECNOLAC_PUBLIC_URL", "https://tecnolac.neoapps.com.br")
	if validateEnvironment(dir) == nil {
		t.Fatal("development with production URL accepted")
	}
	t.Setenv("TECNOLAC_ENV", "production")
	os.WriteFile(filepath.Join(dir, ".tecnolac-environment"), []byte("production\n"), 0600)
	if validateEnvironment(dir) == nil {
		t.Fatal("production would create database")
	}
	os.WriteFile(filepath.Join(dir, "tecnolac.db"), []byte("existing"), 0600)
	if e := validateEnvironment(dir); e != nil {
		t.Fatal(e)
	}
	t.Setenv("TECNOLAC_PUBLIC_URL", "http://tecnolac.neoapps.com.br")
	if validateEnvironment(dir) == nil {
		t.Fatal("insecure production URL accepted")
	}
}
func TestEnvironmentHeadersAndBanner(t *testing.T) {
	s, _ := testServer(t)
	t.Setenv("TECNOLAC_ENV", "development")
	t.Setenv("TECNOLAC_PUBLIC_URL", "")
	w := req(s, "GET", "/login", nil, false)
	if w.Header().Get("X-Tecnolac-Environment") != "development" || !strings.Contains(w.Body.String(), "DESARROLLO EN ESTA MAC") {
		t.Fatal("development not clearly identified")
	}
	t.Setenv("TECNOLAC_ENV", "production")
	t.Setenv("TECNOLAC_PUBLIC_URL", "https://tecnolac.neoapps.com.br")
	w = req(s, "GET", "/login", nil, false)
	if w.Header().Get("X-Tecnolac-Environment") != "production" || strings.Contains(w.Body.String(), "DESARROLLO EN ESTA MAC") || !strings.Contains(w.Body.String(), "PRODUCCIÓN") {
		t.Fatal("production not identified")
	}
}
func TestProductionStartupDoesNotSeedOrRewriteRecords(t *testing.T) {
	s, dir := testServer(t)
	original, _ := json.Marshal(s.store.snapshot())
	s.store.sql.Close()
	t.Setenv("TECNOLAC_ENV", "production")
	t.Setenv("TECNOLAC_PUBLIC_URL", "https://tecnolac.neoapps.com.br")
	// New seed files must not add records to production during deployment.
	os.WriteFile(filepath.Join(dir, "documentos-iniciales.json"), []byte(`[{"id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","storage_name":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.pdf","title":"Should not import"}]`), 0600)
	again, e := openStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer again.sql.Close()
	got, _ := json.Marshal(again.snapshot())
	if string(got) != string(original) {
		t.Fatal("production records changed on startup")
	}
	again.sql.Close()
	if e := os.Remove(filepath.Join(dir, "tecnolac.db")); e != nil {
		t.Fatal(e)
	}
	// An initialized SQLite database is required even when legacy JSON exists.
	if _, e := openStore(dir); e == nil {
		t.Fatal("production initialized from legacy seed")
	}
}

func TestProductionNeverUsesDevelopmentPassword(t *testing.T) {
	t.Setenv("TECNOLAC_ENV", "production")
	t.Setenv("TECNOLAC_PASSWORD", "")
	if loginPassword() != "" {
		t.Fatal("production fell back to public development password")
	}
	t.Setenv("TECNOLAC_ENV", "development")
	if loginPassword() != developmentPassword {
		t.Fatal("development default missing")
	}
}
