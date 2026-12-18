package agent

import (
	"context"
	"errors"
	"io"
	"mouse/internal/auth"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestRetry(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "example")
	p := Provider{Name: auth.Router}
	old := httpClient
	defer func() { httpClient = old }()
	attempts := 0
	httpClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return &http.Response{StatusCode: 503, Status: "503 Unavailable", Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`))}, nil
	})}
	var retry bool
	m, _, err := p.Complete(context.Background(), nil, func(e Event) {
		if e.RetryAt.After(time.Now()) {
			retry = true
		}
	})
	if err != nil || !retry || attempts != 2 || m.Text != "ok" {
		t.Fatal(err, retry, attempts, m)
	}
	attempts = 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, _, err = p.Complete(ctx, nil, func(e Event) { cancel() })
	if !errors.Is(err, context.Canceled) || attempts != 1 {
		t.Fatal(err, attempts)
	}
}

func TestRetryPolicy(t *testing.T) {
	for _, tc := range []struct {
		err     error
		attempt int
		want    time.Duration
	}{
		{auth.ErrLogin, 0, 0}, {io.ErrUnexpectedEOF, 0, 0}, {temporaryError{after: "6"}, 1, 6 * time.Second},
		{temporaryError{after: "120"}, 0, 0}, {temporaryError{}, 1, 2 * time.Second}, {temporaryError{}, 2, 0},
	} {
		if got := retryDelay(tc.err, tc.attempt); got != tc.want {
			t.Fatalf("got %s, want %s", got, tc.want)
		}
	}
}
