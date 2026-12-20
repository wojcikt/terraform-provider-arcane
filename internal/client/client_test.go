package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNew(t *testing.T) {
	t.Parallel()

	t.Run("normalizes endpoint and sends auth headers", func(t *testing.T) {
		t.Parallel()

		var gotAPIKey string
		var gotUserAgent string
		var gotPath string

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotAPIKey = r.Header.Get(apiKeyHeader)
			gotUserAgent = r.Header.Get("User-Agent")
			gotPath = r.URL.Path
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		c, err := New(srv.URL+"/api///", "secret-key", "0.1.0", WithHTTPClient(srv.Client()))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		resp, err := c.HealthCheckWithResponse(context.Background())
		if err != nil {
			t.Fatalf("HealthCheckWithResponse error: %v", err)
		}
		if resp.StatusCode() != http.StatusOK {
			t.Fatalf("status = %d, want %d", resp.StatusCode(), http.StatusOK)
		}
		if gotAPIKey != "secret-key" {
			t.Errorf("%s header = %q, want %q", apiKeyHeader, gotAPIKey, "secret-key")
		}
		if gotUserAgent != "terraform-provider-arcane/0.1.0" {
			t.Errorf("User-Agent header = %q, want %q", gotUserAgent, "terraform-provider-arcane/0.1.0")
		}
		if gotPath != "/api/health" {
			t.Errorf("request path = %q, want %q", gotPath, "/api/health")
		}
	})

	t.Run("validates endpoint and api key", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name     string
			endpoint string
			apiKey   string
		}{
			{name: "empty endpoint", endpoint: "", apiKey: "k"},
			{name: "relative endpoint", endpoint: "/api", apiKey: "k"},
			{name: "unsupported scheme", endpoint: "ftp://example.com/api", apiKey: "k"},
			{name: "missing host", endpoint: "https://", apiKey: "k"},
			{name: "empty api key", endpoint: "https://example.com/api", apiKey: "   "},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				if _, err := New(tc.endpoint, tc.apiKey, "test"); err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})
}
