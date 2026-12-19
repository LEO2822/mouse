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

func TestAutomaticCompaction(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	root := t.TempDir()
	requests := 0
	mock(t, func(r *http.Request) string {
		requests++
		var body struct {
			Messages []struct{ Role, Content string }
			Tools    []object
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		m := body.Messages
		switch requests {
		case 1:
			return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"bash","arguments":"{\"command\":\"echo marker\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":7900,"completion_tokens":100}}`
		case 2:
			if len(body.Tools) != 0 || m[3].Content != "exit 0\nmarker\n" {
				t.Fatal(body)
			}
			return `data: {"choices":[{"delta":{"content":"progress"},"finish_reason":"stop"}],"usage":{"prompt_tokens":8000,"completion_tokens":5}}`
		default:
			if len(m) != 3 || !strings.Contains(m[1].Content, "progress") || m[2].Content != "task" || len(body.Tools) != 1 {
				t.Fatal(body)
			}
			return `data: {"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":1}}`
		}
	})
	p := Provider{Name: auth.Router, Window: 10000, Limits: Limits{Steps: 3}}
	var visible string
	turn, err := p.Run(t.Context(), root, Full, "task", nil, nil, func(e Event) { visible += e.Delta })
	if err != nil || requests != 3 || visible != "done" || turn.Usage != (Usage{16900, 106}) || turn.Runs != 1 {
		t.Fatal(err, requests, visible, turn)
	}
	h := NewHistory(root, root, p.Name)
	if err := h.Append(turn); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(h.path)
	if err != nil || !strings.Contains(string(data), "marker") {
		t.Fatal("lost transcript", err)
	}
	saved, err := Resume(root, root, p.Name)
	if err != nil || saved.LastReply() != "done" || len(saved.Messages()) != 3 || saved.Messages()[1].Text != "task" {
		t.Fatal(err, saved)
	}
}

func TestCompactionFailureKeepsHistory(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	mock(t, func(r *http.Request) string { return `data: {"choices":[{"delta":{},"finish_reason":"stop"}]}` })
	p := Provider{Name: auth.Router, Window: 10000, PreviousTokens: 9000}
	history := []Message{{Role: "assistant", Text: "old"}}
	turn, err := p.Run(t.Context(), t.TempDir(), Full, "new", history, nil, func(Event) {})
	if err == nil || !strings.Contains(err.Error(), "automatic compaction") || history[0].Text != "old" || turn.Messages[0].Text != "new" {
		t.Fatal(err, history, turn)
	}
}
