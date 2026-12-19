package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

type demoTransport struct{ retried atomic.Bool }

func (d *demoTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	data := `{"data":[{"id":"sample/alpha","supported_parameters":["tools"],"context_length":128000},{"id":"sample/beta","supported_parameters":["tools"],"context_length":256000,"reasoning":{"supported_efforts":["max","xhigh","high","medium","low"]}}]}`
	var body io.ReadCloser = io.NopCloser(strings.NewReader(data))
	if r.Method == "POST" {
		var request struct {
			Messages  []struct{ Role, Content string }
			Tools     []json.RawMessage
			Reasoning struct{ Effort string }
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			return nil, err
		}
		last := request.Messages[len(request.Messages)-1]
		if last.Content == "retry" && !d.retried.Swap(true) {
			return &http.Response{StatusCode: 503, Status: "503 Unavailable", Header: http.Header{"Retry-After": {"2"}}, Body: http.NoBody}, nil
		}
		reader, writer := io.Pipe()
		body = reader
		go func() {
			defer writer.Close()
			var chunks []string
			delay := 180 * time.Millisecond
			select {
			case <-time.After(time.Second):
			case <-r.Context().Done():
				return
			}
			switch {
			case len(request.Tools) == 0:
				chunks = strings.Fields("Session summary for the terminal test.")
				for i := range chunks {
					chunks[i] += " "
				}
			case last.Role == "tool":
				chunks = []string{"The command ", "returned ", "a result."}
			case last.Content == "Keep it short":
				chunks = []string{"I’ll keep it short."}
			case last.Content == "Run the checks next":
				chunks = []string{"Starting the queued task."}
			case last.Content == "tool":
				fmt.Fprintln(writer, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"test","function":{"name":"bash","arguments":"{\"command\":\"sleep 2\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":45,"completion_tokens":13}}`)
				return
			case last.Content == "retry":
				chunks = []string{"The provider ", "is available ", "again."}
			case strings.Contains(last.Content, "fixture greeting"):
				chunks = []string{"The file contains ", "a sample greeting."}
			case last.Content == "highlight":
				chunks = []string{"## Code review\n\n", "- [x] **Run `go test` locally**\n\n", "```go\nfunc greet() string {\n", "    return \"hello\" // Message\n}\n```\n\n", "Effort received by the test server: `" + request.Reasoning.Effort + "`."}
			case last.Content == "burst":
				chunks = []string{"## Quick check\n\nThe **first step** is to run the tests. You can keep typing while the reply appears.\n\n```sh\ngo test ./...\n```\n\n| Task | Command |\n| --- | --- |\n| Tests | `go test ./...` |\n| Build | `go build .` |\n\nRead the [Go docs](https://go.dev/doc/) for more details."}
				delay = 0
			case strings.Contains(last.Content, "markdown"):
				answer := "I can help you work on **Mouse**.\n\n- **Read code** and explain how it works.\n- **Run tests** with `go test ./...`.\n- **Review changes** before you commit.\n\n| Mode | Bash permissions |\n| --- | --- |\n| Restricted | Ask first |\n| Auto | Read-only sandbox |\n| Full access | Run without asking |\n\nType `/mode` to switch."
				chunks = strings.Split(answer, "")
				delay = 18 * time.Millisecond
			default:
				for i := 1; i <= 65; i++ {
					chunks = append(chunks, fmt.Sprintf("Line %02d. A streamed reply.\n", i))
				}
			}
			for _, part := range chunks {
				token, _ := json.Marshal(part)
				if _, e := fmt.Fprintf(writer, "data: {\"choices\":[{\"delta\":{\"content\":%s}}]}\n\n", token); e != nil {
					return
				}
				select {
				case <-time.After(delay):
				case <-r.Context().Done():
					return
				}
			}
			fmt.Fprintln(writer, `data: {"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":25,"completion_tokens":400}}`)
		}()
	}
	return &http.Response{StatusCode: 200, Body: body}, nil
}
func TestLive(t *testing.T) {
	if os.Getenv("MOUSE_TEST_TERMINAL") != "1" {
		t.Skip()
	}
	t.Setenv("OPENROUTER_API_KEY", "example")
	old := http.DefaultTransport
	http.DefaultTransport = &demoTransport{}
	defer func() { http.DefaultTransport = old }()
	a, e := New(t.TempDir(), t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(a.dir, "greeting.txt"), []byte("fixture greeting"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = tea.NewProgram(a).Run(); e != nil {
		t.Fatal(e)
	}
}
