package agent

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mouse/internal/auth"
)

func TestRedirectDuringBash(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	in := make(chan FollowUp, 1)
	calls := 0
	mock(t, func(r *http.Request) string {
		calls++
		if calls == 1 {
			return `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"id","function":{"name":"bash","arguments":"{\"command\":\"while [ ! -f release ]; do sleep 0.05; done; echo finished\"}"}},{"index":1,"id":"later","function":{"name":"bash","arguments":"{\"command\":\"touch wrong\"}"}}]},"finish_reason":"tool_calls"}]}`
		}
		b, _ := io.ReadAll(r.Body)
		for _, want := range []string{"Running in the background", "Skipped after user correction", "new task"} {
			if !strings.Contains(string(b), want) {
				t.Error("missing", want)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0600); err != nil {
			t.Error(err)
		}
		return `data: {"choices":[{"delta":{"content":"done"},"finish_reason":"stop"}]}`
	})
	var moved, settled bool
	turn, err := (Provider{Name: auth.Router}).Run(ctx, dir, Full, "check", nil, in, func(e Event) {
		if e.Command != "" && e.Result == "" {
			in <- FollowUp{Text: "new task"}
		}
		if e.Background {
			moved = true
		}
		if e.Settled != "" {
			settled = true
		}
	})
	if err != nil || !moved || !settled || turn.Runs != 1 || !strings.Contains(turn.Messages[2].Text, "exit 0\nfinished") {
		t.Fatal(turn, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "wrong")); !os.IsNotExist(err) {
		t.Fatal("ran stale tool")
	}
}

func TestStopBackgroundBash(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	in := make(chan FollowUp, 1)
	in <- FollowUp{Text: "redirect"}
	d := directions{inbox: in}
	dir := t.TempDir()
	d.finishJob(ctx, dir, startJob(ctx, dir, "sleep 20", false, ""), func(Event) {})
	cancel()
	select {
	case r := <-d.jobs[0].done:
		if r.err != context.Canceled {
			t.Fatal(r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("background process survived stop")
	}
}
