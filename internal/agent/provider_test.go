package agent

import (
	"context"
	"io"
	"mouse/internal/auth"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func mock(t *testing.T, f func(*http.Request) string) {
	t.Helper()
	old := httpClient
	t.Cleanup(func() { httpClient = old })
	httpClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer example" {
			t.Fatal("missing token")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(f(r)))}, nil
	})}
}
func TestCatalog(t *testing.T) {
	mock(t, func(r *http.Request) string {
		if r.URL.Path == "/v1/models" {
			return `{"models":[{"slug":"hidden"},{"slug":"available","visibility":"list","display_name":"Example"}]}`
		}
		return `{"data":[{"id":"text-only"},{"id":"available","supported_parameters":["tools"]}]}`
	})
	for _, name := range []string{auth.Chat, auth.Router} {
		m, err := (Provider{Name: name}).Models(context.Background(), "example")
		if err != nil || len(m) != 1 || m[0].ID != "available" {
			t.Fatal(m, err)
		}
	}
}
