package agent

import (
	"context"
	"io"
	"mouse/internal/auth"
	"net/http"
	"strings"
	"testing"
)

func TestAgentRoundTrip(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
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
