package bench

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRelay(t *testing.T) {
	r := relay{path: "/v1/chat/completions", key: "test-only-key", model: "fixed"}
	r.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		if req.URL.String() != "https://openrouter.ai/api/v1/chat/completions" || req.Header.Get("Authorization") != "Bearer test-only-key" || bytes.Contains(raw, []byte("blocked")) || !bytes.Contains(raw, []byte("fixed")) {
			t.Fatal(req.URL, string(raw))
		}
		body := `data: {"usage":{"prompt_tokens":45,"completion_tokens":6,"prompt_tokens_details":{"cached_tokens":10}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	_, err := r.exchange(t.Context(), []byte(`{"model":"blocked","plugins":["blocked"],"tools":[{"type":"web_search","name":"blocked"}]}`))
	if err != nil || r.Input != 45 || r.Output != 6 {
		t.Fatal(err, r.usage)
	}
	if _, err = r.payload([]byte(`{"input":[{"content":[{"type":"input_image"}]}]}`)); err == nil {
		t.Fatal("media allowed")
	}
	r.Requests = requestCap
	if _, err = r.exchange(t.Context(), nil); err != errBudget {
		t.Fatal(err)
	}
}

func TestUsageRequired(t *testing.T) {
	r := relay{key: "test-key", client: &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("data: {}\n\n"))}, nil
	})}}
	for _, path := range paths {
		r.path = path
		filtered, err := r.payload([]byte(`{"plugins":["blocked"],"provider":"blocked","tools":[{"type":"web_search","name":"blocked"}],"mcp_servers":["blocked"]}`))
		if err != nil || bytes.Contains(filtered, []byte("blocked")) {
			t.Fatal(err, string(filtered))
		}
		if _, err := r.exchange(t.Context(), []byte("{}")); err == nil || !strings.Contains(err.Error(), "missing provider") {
			t.Fatal(err)
		}
	}
}
