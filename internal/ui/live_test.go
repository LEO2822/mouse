package ui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

type demoTransport struct{}

func (demoTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	data := `{"data":[{"id":"sample/alpha","supported_parameters":["tools"],"context_length":128000},{"id":"sample/beta","supported_parameters":["tools"],"context_length":256000}]}`
	var body io.ReadCloser = io.NopCloser(strings.NewReader(data))
	if r.Method == "POST" {
		reader, writer := io.Pipe()
		body = reader
		go func() {
			defer writer.Close()
			for i := 1; i <= 65; i++ {
				if _, e := fmt.Fprintf(writer, "data: {\"choices\":[{\"delta\":{\"content\":\"Line %02d. A streamed reply.\\n\"}}]}\n\n", i); e != nil {
					return
				}
				select {
				case <-time.After(180 * time.Millisecond):
				case <-r.Context().Done():
					return
				}
			}
			fmt.Fprintln(writer, `data: {"choices":[{"delta":{"content":"**Finished.**"},"finish_reason":"stop"}],"usage":{"prompt_tokens":25,"completion_tokens":400}}`)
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
