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
	r := relay{path: "/v1/responses", key: "test-only-key", model: "fixed"}
	r.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		if req.URL.String() != "https://openrouter.ai/api/v1/responses" || req.Header.Get("Authorization") != "Bearer test-only-key" || bytes.Contains(raw, []byte("blocked")) || !bytes.Contains(raw, []byte("fixed")) || !bytes.Contains(raw, []byte("bash")) {
			t.Fatal(req.URL, string(raw))
		}
		body := `data: {"usage":{"prompt_tokens":45,"completion_tokens":6,"prompt_tokens_details":{"cached_tokens":10}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	_, err := r.exchange(t.Context(), []byte(`{"model":"blocked","plugins":["blocked"],"tools":[{"type":"web_search","name":"blocked"},{"type":"namespace","name":"local","tools":[{"type":"function","name":"bash"},{"type":"web_search","name":"blocked"}]}]}`))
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

func TestAccounting(t *testing.T) {
	body := `data: {"message":{"usage":{"input_tokens":2,"cache_read_input_tokens":10,"cache_creation_input_tokens":4}}}
data: {"usage":{"output_tokens":3,"cost":0.25}}`
	r := relay{model: "test/model", key: "not-a-real-key", path: paths["claude"]}
	r.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	for i := 1; i <= 2; i++ {
		if _, err := r.exchange(t.Context(), []byte("{}")); err != nil || r.Input != 16*i || r.Output != 3*i || r.CostUSD == nil || *r.CostUSD != float64(i)/4 {
			t.Fatal(err, r.usage)
		}
	}
	body = `data: {"usage":{"input_tokens":2,"output_tokens":3}}`
	if _, err := r.exchange(t.Context(), []byte("{}")); err != nil || r.CostUSD != nil {
		t.Fatal("partial cost", err, r.usage)
	}
}
