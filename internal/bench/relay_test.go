package bench

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testToken(context.Context) (string, error) { return "test-only-key", nil }

func TestRelay(t *testing.T) {
	r := relay{token: testToken, model: "fixed"}
	r.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		if req.URL.String() != "https://api.openai.com/v1/responses" || req.Header.Get("Authorization") != "Bearer test-only-key" || bytes.Contains(raw, []byte("blocked")) || !bytes.Contains(raw, []byte("fixed")) || !bytes.Contains(raw, []byte("bash")) || !bytes.Contains(raw, []byte(`"name":"functions"`)) || bytes.Contains(raw, []byte("max_output_tokens")) {
			t.Fatal(req.URL, string(raw))
		}
		body := `data: {"type":"response.completed","response":{"model":"fixed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}],"usage":{"input_tokens":45,"output_tokens":6,"input_tokens_details":{"cached_tokens":10}}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	_, err := r.exchange(t.Context(), []byte(`{"input":[{"role":"user","content":"solve"}],"model":"blocked","plugins":["blocked"],"tools":[{"type":"function","name":"exec_command"},{"type":"web_search","name":"blocked"},{"type":"namespace","name":"local","tools":[{"type":"function","name":"bash"},{"type":"web_search","name":"blocked"}]}]}`))
	if err != nil || r.Input != 45 || r.Output != 6 || r.PeakTools != 2 || r.FilteredTools != 2 {
		t.Fatal(err, r.usage)
	}
	for _, bad := range []string{"null", "{", `{"input":[{"content":[{"type":"input_image"}]}]}`} {
		if _, err = r.payload([]byte(bad)); !errors.Is(err, errContent) {
			t.Fatal("expected unsupported request", err)
		}
	}
	if _, err = r.payload(make([]byte, requestBytes+1)); !errors.Is(err, errBudget) {
		t.Fatal("missing request cutoff", err)
	}
	r.Requests = requestCap
	if _, err = r.exchange(t.Context(), nil); err != errBudget {
		t.Fatal(err)
	}
}

func TestAccount(t *testing.T) {
	valid := `data: {"type":"response.completed","response":{"model":"fixed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}],"usage":{"input_tokens":2,"output_tokens":3}}}`
	for _, body := range []string{
		`data: {}`, "data: {", valid + "\n" + valid,
		strings.Replace(valid, "completed", "failed", 1),
		strings.Replace(valid, "completed", "incomplete", 1),
		strings.Replace(valid, "fixed", "other", 1),
		strings.Replace(valid, "fixed", "", 1),
		strings.Replace(valid, `"usage"`, `"reasoning":{"effort":"low"},"usage"`, 1),
		strings.Replace(valid, `"input_tokens":2`, `"input_tokens":0`, 1),
	} {
		r := relay{model: "fixed"}
		if _, err := r.clientStream([]byte(body)); err == nil {
			t.Fatalf("accepted %q", body)
		}
	}
	r := relay{model: "fixed"}
	for i := 1; i <= 2; i++ {
		if _, err := r.clientStream([]byte(valid)); err != nil || r.Input != 2*i || r.Output != 3*i || r.Reported != i {
			t.Fatal(err, r.usage)
		}
	}
	if _, err := r.clientStream([]byte(strings.Replace(valid, "tokens\":3", "tokens\":4097", 1))); !errors.Is(err, errBudget) || r.Output != 4103 {
		t.Fatal(err, r.usage)
	}
}

func TestRejectMissingLoginAndCredentialEcho(t *testing.T) {
	input := []byte(`{"input":[{"role":"user","content":"solve"}]}`)
	r := relay{token: func(context.Context) (string, error) { return "", errors.New("secret") }}
	if _, err := r.exchange(t.Context(), input); err == nil || strings.Contains(err.Error(), "secret") || r.Requests != 0 {
		t.Fatal(err)
	}
	r.token = testToken
	r.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(req.Header.Get("Authorization")))}, nil
	})}
	if data, err := r.exchange(t.Context(), input); err == nil || data != nil || strings.Contains(err.Error(), "test-only-key") {
		t.Fatal(err)
	}
}

func TestClientStream(t *testing.T) {
	r := relay{model: "fixed"}
	raw := `: private comment
data: {"type":"response.created","response":{"id":"r","metadata":"private"}}
data: {"type":"response.output_text.delta","delta":"ok"}
data: {"type":"response.completed","account":"private","response":{"model":"fixed","id":"r","user":"private","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}],"usage":{"input_tokens":2,"output_tokens":1,"credits":"private"}}}
data: [DONE]`
	body, err := r.clientStream([]byte(raw))
	if err != nil || bytes.Contains(body, []byte("private")) || !bytes.Contains(body, []byte(`"delta":"ok"`)) || !bytes.Contains(body, []byte(`"id":"r"`)) {
		t.Fatal(err, string(body))
	}
	for _, output := range []string{`[]`, `[{"type":"reasoning"}]`, `[{"type":"function_call","name":"run","call_id":"a","arguments":"{"}]`, `[{"type":"message","content":[{"type":"image"}]}]`} {
		if data, err := r.clientStream([]byte(strings.Replace(raw, `[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"done"}]}]`, output, 1))); err == nil || data != nil {
			t.Fatalf("accepted unsupported output %s", output)
		}
	}
}
