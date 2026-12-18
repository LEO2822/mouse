package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

type demoTransport struct{}

func (demoTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	data := `{"data":[{"id":"sample/alpha","supported_parameters":["tools"],"context_length":128000},{"id":"sample/beta","supported_parameters":["tools"],"context_length":256000}]}`
	var body io.ReadCloser = io.NopCloser(strings.NewReader(data))
	if r.Method == "POST" {
		request, _ := io.ReadAll(r.Body)
		reader, writer := io.Pipe()
		body = reader
		go func() {
			defer writer.Close()
			var chunks []string
			delay := 180 * time.Millisecond
			if strings.Contains(string(request), "markdown") {
				answer := "I can help you work on **Mouse**.\n\n- **Read code** and explain how it works.\n- **Run tests** with `go test ./...`.\n- **Review changes** before you commit.\n\n| Mode | Bash permissions |\n| --- | --- |\n| Restricted | Ask first |\n| Auto | Read-only sandbox |\n| Full access | Run without asking |\n\nType `/mode` to switch."
				chunks = strings.Split(answer, "")
				delay = 18 * time.Millisecond
			} else {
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
	http.DefaultTransport = demoTransport{}
	defer func() { http.DefaultTransport = old }()
	a, e := New(t.TempDir(), t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = tea.NewProgram(a).Run(); e != nil {
		t.Fatal(e)
	}
}
