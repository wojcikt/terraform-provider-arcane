package client

//go:generate go tool oapi-codegen -config oapi-codegen.yaml openapi.json

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTimeout = 30 * time.Second
	apiKeyHeader   = "X-Api-Key"
)

// New constructs an Arcane API client with authentication and HTTP defaults.
func New(endpoint, apiKey, version string, opts ...ClientOption) (*ClientWithResponses, error) {
	trimmedEndpoint := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if trimmedEndpoint == "" {
		return nil, errors.New("arcane endpoint must not be empty")
	}

	parsed, err := url.ParseRequestURI(trimmedEndpoint)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid arcane endpoint %q: must be an absolute URL with scheme and host", endpoint)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("invalid arcane endpoint %q: scheme must be http or https", endpoint)
	}

	trimmedKey := strings.TrimSpace(apiKey)
	if trimmedKey == "" {
		return nil, errors.New("arcane API key must not be empty")
	}

	userAgent := "terraform-provider-arcane/" + version

	clientOptions := []ClientOption{
		WithHTTPClient(&http.Client{Timeout: defaultTimeout}),
		WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set(apiKeyHeader, trimmedKey)
			req.Header.Set("User-Agent", userAgent)
			return nil
		}),
	}
	clientOptions = append(clientOptions, opts...)

	apiClient, err := NewClientWithResponses(trimmedEndpoint, clientOptions...)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize arcane client: %w", err)
	}

	return apiClient, nil
}
