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
				return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"id","function":{"name":"bash","arguments":"{\"command\":\"echo hello\"}"}}]},"finish_reason":"tool_calls"}]}`
			}
			b, _ := io.ReadAll(r.Body)
			want := "Denied by user"
			if allow {
				want = "exit 0\\nhello"
			}
			if !strings.Contains(string(b), want) {
				t.Error("missing tool result")
			}
			return `data: {"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}]}`
		})
		var streamed string
		p := Provider{Name: auth.Router}
		turn, err := p.Run(context.Background(), t.TempDir(), Restricted, "test", nil, func(e Event) {
			if e.Approval != nil {
				e.Approval <- allow
			}
			streamed += e.Delta
		})
		if err != nil || n != 2 || streamed != "done" || len(turn.Messages) != 4 || (turn.Runs == 1) != allow {
			t.Fatal(turn, err)
		}
	}
}
