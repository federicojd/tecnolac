package main

import (
	"strings"
	"testing"
)

func TestVersionVisibleMatchesRunningBinary(t *testing.T) {
	previous := buildVersion
	defer func() { buildVersion = previous }()
	s, _ := testServer(t)
	for _, mode := range []string{"development", "production"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("TECNOLAC_ENV", mode)
			if mode == "production" {
				t.Setenv("TECNOLAC_PUBLIC_URL", "https://example.test")
			} else {
				t.Setenv("TECNOLAC_PUBLIC_URL", "")
			}
			buildVersion = mode + "-test-20261228"
			for _, path := range []string{"/login", "/", "/products", "/documents"} {
				w := req(s, "GET", path, nil, path != "/login")
				if w.Code != 200 {
					t.Fatalf("%s status %d", path, w.Code)
				}
				if !strings.Contains(w.Body.String(), "Versión "+buildVersion) {
					t.Fatalf("%s does not show binary version", path)
				}
				if w.Header().Get("X-Tecnolac-Version") != buildVersion {
					t.Fatal("visible version and header differ")
				}
			}
		})
	}
}
