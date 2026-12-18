package agent

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"
)

type temporaryError struct {
	error
	after string
}

func retryDelay(err error, attempt int) time.Duration {
	if attempt >= 2 {
		return 0
	}
	backoff := time.Second << attempt
	var temporary temporaryError
	if errors.As(err, &temporary) {
		if seconds, e := strconv.ParseUint(temporary.after, 10, 32); e == nil {
			backoff = max(backoff, time.Duration(seconds)*time.Second)
		} else if deadline, e := http.ParseTime(temporary.after); e == nil {
			backoff = max(backoff, time.Until(deadline))
		}
		if backoff > 30*time.Second {
			return 0
		}
		return backoff
	}
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return backoff
	}
	return 0
}

// Retry only the current request, before a response stream has opened.
func (p Provider) openStream(ctx context.Context, path, key string, body object, send func(Event)) (io.ReadCloser, error) {
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		r, err := p.request(ctx, path, key, body)
		delay := retryDelay(err, attempt)
		if delay == 0 || ctx.Err() != nil {
			return r, err
		}
		send(Event{RetryAt: time.Now().Add(delay)})
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
}
