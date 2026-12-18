package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"mouse/internal/auth"
)

func TestCompactAndResume(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	root := t.TempDir()
	h := NewHistory(root, "project", auth.Router)
	p := Provider{Name: auth.Router}
	mock(t, func(r *http.Request) string {
		var body struct {
			Messages []struct{ Role, Content string }
			Tools    []object
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if len(body.Tools) != 0 || body.Messages[0].Content != summaryPrompt || body.Messages[1].Content != "original prompt" {
			t.Fatal(body)
		}
		return `data: {"choices":[{"delta":{"content":"Saved progress"},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":8}}`
	})
	if err := h.Append(Turn{Messages: []Message{{Role: "user", Text: "original prompt"}, {Role: "assistant", Text: "original reply"}}}); err != nil {
		t.Fatal(err)
	}
	checkpoint, err := p.Compact(context.Background(), h.Messages(), func(Event) {})
	if err != nil || checkpoint.Usage.Out != 8 || !checkpoint.Compacted {
		t.Fatal(checkpoint, err)
	}
	if err = h.Append(checkpoint); err != nil {
		t.Fatal(err)
	}
	if err = h.Append(Turn{Messages: []Message{{Role: "user", Text: "continue"}}}); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(h.path)
	if err != nil || !strings.Contains(string(saved), "original prompt") {
		t.Fatal("lost original history")
	}
	h, err = Resume(root, "project", auth.Router)
	if err != nil {
		t.Fatal(err)
	}
	if got := h.Messages(); len(got) != 2 || got[0].Role != "assistant" || !strings.Contains(got[0].Text, "Saved progress") || got[1].Text != "continue" {
		t.Fatal(got)
	}
}

func TestSummaryCannotExecuteTools(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	mock(t, func(*http.Request) string {
		return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"bash","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`
	})
	p := Provider{Name: auth.Router}
	got, err := p.Compact(context.Background(), []Message{{Role: "user", Text: "Hi"}}, func(e Event) { t.Fatalf("unexpected event %v", e) })
	if err == nil || got.Compacted {
		t.Fatal("accepted tool call as a summary")
	}
}
