package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mouse/internal/agent"
)

type scriptedTransport func(*http.Request) (*http.Response, error)

func (f scriptedTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRunOnce(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	root, dir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "config.json"), []byte(`{"Provider":"OpenRouter","Model":"test","Mode":"full access","Effort":"high"}`), 0600); err != nil {
		t.Fatal(err)
	}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = scriptedTransport(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		data := `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"bash","arguments":"{\"command\":\"touch marker\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":40,"completion_tokens":10}}`
		if strings.Contains(string(body), "exit 0") {
			data = `data: {"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":60,"completion_tokens":5}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	for _, full := range []bool{false, true} {
		var buf bytes.Buffer
		err := runOnce(t.Context(), root, dir, agent.Limits{}, full, 5*time.Second, strings.NewReader("task"), &buf)
		var got result
		if e := json.Unmarshal(buf.Bytes(), &got); e != nil {
			t.Fatal(e, err)
		}
		_, stat := os.Stat(filepath.Join(dir, "marker"))
		if !full {
			if err == nil || !strings.Contains(got.Error, "approval") || !os.IsNotExist(stat) {
				t.Fatal(err, got, stat)
			}
		} else if err != nil || stat != nil || got.Reply != "done" || got.Commands != 1 || got.Input != 100 || got.Output != 15 || got.Effort != "high" {
			t.Fatal(err, got, stat)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "sessions")); !os.IsNotExist(err) {
		t.Fatal("unexpected session")
	}
	http.DefaultTransport = scriptedTransport(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	var buf bytes.Buffer
	err := runOnce(t.Context(), root, dir, agent.Limits{}, false, 20*time.Millisecond, strings.NewReader("task"), &buf)
	var got result
	if !errors.Is(err, context.DeadlineExceeded) || json.Unmarshal(buf.Bytes(), &got) != nil || got.Error == "" {
		t.Fatal(err, buf.String())
	}
}
