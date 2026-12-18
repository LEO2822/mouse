package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"mouse/internal/auth"
)

func TestSystemPrompt(t *testing.T) {
	history := []Message{
		{Role: "user", Text: "Where am I?"},
		{Role: "assistant", Calls: []Call{{ID: "id", Name: "bash", Args: `{"command":"pwd"}`}}},
		{Role: "tool", ResultID: "id", Text: "/project"},
	}
	if strings.TrimSpace(instructions) == "" {
		t.Fatal("empty system prompt")
	}
	for _, h := range [][]Message{history[:1], history} {
		router := routerBody("test", h)
		chat := chatBody("test", h)
		messages := router["messages"].([]object)
		if messages[0]["role"] != "system" || messages[0]["content"] != instructions {
			t.Fatal("missing initial system message")
		}
		if chat["instructions"] != instructions {
			t.Fatal("missing response instructions")
		}
		encoded, err := json.Marshal(instructions)
		if err != nil {
			t.Fatal(err)
		}
		for _, body := range []object{router, chat} {
			payload, err := json.Marshal(body)
			if err != nil || strings.Count(string(payload), string(encoded)) != 1 {
				t.Fatalf("expected one copy of the prompt in the request, marshal error: %v", err)
			}
		}
	}
}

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
