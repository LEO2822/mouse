package agent

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"mouse/internal/auth"
)

func TestSteerStream(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	in := make(chan FollowUp, 1)
	calls := 0
	old := httpClient
	defer func() { httpClient = old }()
	httpClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		var body io.ReadCloser
		if calls == 1 {
			reader, writer := io.Pipe()
			body = reader
			go func() {
				defer writer.Close()
				io.WriteString(writer, "data: {\"choices\":[{\"delta\":{\"content\":\"first part\"}}]}\n\n")
				<-r.Context().Done()
			}()
		} else {
			b, _ := io.ReadAll(r.Body)
			for _, part := range []string{"initial", "first part", "correction", "file contents"} {
				if !strings.Contains(string(b), part) {
					t.Error("missing", part)
				}
			}
			body = io.NopCloser(strings.NewReader(`data: {"choices":[{"delta":{"content":"changed"},"finish_reason":"stop"}]}` + "\n\n"))
		}
		return &http.Response{StatusCode: 200, Body: body}, nil
	})}
	var events []string
	turn, err := (Provider{Name: auth.Router}).Run(ctx, t.TempDir(), Full, "initial", nil, in, func(e Event) {
		if e.Delta == "first part" {
			in <- FollowUp{"correction", "file contents"}
		}
		if e.Steered != "" || e.Delta != "" {
			events = append(events, e.Delta+e.Steered)
		}
	})
	if err != nil || calls != 2 || strings.Join(events, ",") != "first part,correction,changed" || len(turn.Messages) != 4 || turn.Messages[2].Text != "correction" {
		t.Fatal(err, events, turn)
	}
}
