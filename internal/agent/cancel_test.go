package agent

import (
	"context"
	"errors"
	"io"
	"mouse/internal/auth"
	"net/http"
	"testing"
	"time"
)

func TestCancelWhileReading(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r, w := io.Pipe()
	defer w.Close()
	previous := httpClient
	defer func() { httpClient = previous }()
	httpClient = &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: r}, nil
	})}
	go func() { io.WriteString(w, `data: {"choices":[{"delta":{"content":"hello"}}]}`+"\n") }()
	timer := time.AfterFunc(time.Second, func() { t.Error("read blocked after cancellation"); w.Close() })
	defer timer.Stop()
	p := Provider{Name: auth.Router}
	_, _, err := p.Complete(ctx, nil, func(string) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
