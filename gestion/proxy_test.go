package main

import (
	"net/http/httptest"
	"testing"
)

func TestProxyHeadersOnlyTrustedLocally(t *testing.T) {
	t.Setenv("TECNOLAC_PUBLIC_URL", "https://tecnolac.neoapps.com.br")
	r := httptest.NewRequest("GET", "http://example.test/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Real-IP", "203.0.113.8")
	if !secureRequest(r) || clientIP(r) != "203.0.113.8" {
		t.Fatal("local proxy headers ignored")
	}
	r.RemoteAddr = "198.51.100.9:1234"
	if secureRequest(r) || clientIP(r) != "198.51.100.9" {
		t.Fatal("untrusted headers accepted")
	}
	r.RemoteAddr = "127.0.0.1:1234"
	t.Setenv("TECNOLAC_PUBLIC_URL", "")
	if secureRequest(r) {
		t.Fatal("local mode trusted proxy headers")
	}
}
