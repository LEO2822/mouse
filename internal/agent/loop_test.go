package agent

import (
	"context"
	"encoding/json"
	"io"
	"mouse/internal/auth"
	"net/http"
	"strings"
	"testing"
)

func TestParallelRoundTrip(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	requests := 0
	mock(t, func(r *http.Request) string {
		requests++
		var body struct {
			Messages []struct {
				ID      string `json:"tool_call_id"`
				Content string
			}
			Tools json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if requests == 1 {
			if !strings.Contains(string(body.Tools), `"independent_read"`) {
				t.Fatal("missing scheduling hint")
			}
			return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"bash","arguments":"{\"command\":\"echo one\",\"independent_read\":true}"}},{"index":1,"id":"b","function":{"name":"bash","arguments":"{\"command\":\"exit 6\",\"independent_read\":true}"}}]},"finish_reason":"tool_calls"}]}`
		}
		m := body.Messages
		if len(m) != 5 || m[3].ID != "a" || m[3].Content != "exit 0\none\n" ||
			m[4].ID != "b" || m[4].Content != "exit status 6\n" {
			t.Fatal("unexpected tool responses", m)
		}
		return `data: {"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}]}`
	})
	parallel := false
	turn, err := (Provider{Name: auth.Router}).Run(t.Context(), t.TempDir(), Full, "test", nil, nil, func(e Event) {
		parallel = parallel || e.Remaining == 2
	})
	if err != nil || !parallel || requests != 2 || turn.Runs != 2 {
		t.Fatal(err, parallel, requests, turn)
	}
}

func TestAgentRoundTrip(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	t.Run("cancel removes saved logs", testTurnRemovesLogs)
	for _, allow := range []bool{true, false} {
		n := 0
		mock(t, func(r *http.Request) string {
			n++
			if n == 1 {
				return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"id","function":{"name":"bash","arguments":"{\"command\":\"echo hello\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":500,"completion_tokens":50}}`
			}
			b, _ := io.ReadAll(r.Body)
			want := "Denied by user"
			if allow {
				want = "exit 0\\nhello"
			}
			if !strings.Contains(string(b), want) {
				t.Error("missing tool result")
			}
			return `data: {"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":610,"completion_tokens":10}}`
		})
		var streamed string
		var events []string
		p := Provider{Name: auth.Router}
		turn, err := p.Run(context.Background(), t.TempDir(), Restricted, "test", nil, nil, func(e Event) {
			if e.Approval != nil {
				events = append(events, "ask")
				e.Approval <- allow
			} else if e.Result != "" {
				events = append(events, "result")
			} else if e.Command != "" {
				events = append(events, "run")
			}
			streamed += e.Delta
		})
		wantEvents := "ask,result"
		if allow {
			wantEvents = "ask,run,result"
		}
		if strings.Join(events, ",") != wantEvents {
			t.Fatal(events)
		}
		if turn.ContextTokens != 620 || turn.Usage.In != 1110 {
			t.Fatal("context should only count the latest request", turn)
		}
		if err != nil || n != 2 || streamed != "done" || len(turn.Messages) != 4 || (turn.Runs == 1) != allow {
			t.Fatal(turn, err)
		}
	}
}

func TestTurnLimits(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	for _, tc := range []struct {
		limits         Limits
		requests, runs int
		want           string
	}{
		{Limits{}, 16, 32, "model request limit"},
		{Limits{Steps: 1}, 1, 2, "model request limit"},
		{Limits{Commands: 1}, 1, 1, "command limit"},
		{Limits{Steps: 20, Commands: 35}, 18, 35, "command limit"},
	} {
		requests := 0
		mock(t, func(*http.Request) string {
			requests++
			return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a","function":{"name":"bash","arguments":"{\"command\":\"true\",\"independent_read\":true}"}},{"index":1,"id":"b","function":{"name":"bash","arguments":"{\"command\":\"true\",\"independent_read\":true}"}}]},"finish_reason":"tool_calls"}]}`
		})
		p := Provider{Name: auth.Router, Limits: tc.limits}
		turn, err := p.Run(t.Context(), t.TempDir(), Full, "test", nil, nil, func(Event) {})
		if err == nil || !strings.Contains(err.Error(), tc.want) || requests != tc.requests || turn.Runs != tc.runs {
			t.Fatalf("%+v: %d requests, %d runs, %v", tc.limits, requests, turn.Runs, err)
		}
	}
}
