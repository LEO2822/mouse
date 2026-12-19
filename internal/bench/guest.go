package bench

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

//go:embed guest.py
var guestScript string

var paths = map[string]string{"mouse": "/v1/chat/completions", "codex": "/v1/responses", "claude": "/v1/messages"}

type frame struct {
	Request, Source []byte
	Done            bool
	Exit            int
	Log             string
}

func (r *relay) solve(ctx context.Context, bin, agent, prompt string) (result frame, err error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	r.path = paths[agent]
	cmd, cleanup := virtualMachine(ctx, guestScript, "--tmpfs", "/home", "--mount", "type=bind,source="+bin+",target=/opt/bench,readonly")
	var diagnostic bounded
	cmd.Stderr = &diagnostic
	out, err := cmd.StdoutPipe()
	if err != nil {
		return result, err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return result, err
	}
	if err = cmd.Start(); err != nil {
		return result, err
	}
	defer func() {
		in.Close()
		if err != nil {
			cancel()
		}
		wait := cmd.Wait()
		if e := cleanup(); e != nil {
			err = e
		} else if err == nil && wait != nil {
			err = fmt.Errorf("guest: %w %.500q", wait, diagnostic.data)
		} else if err != nil && len(diagnostic.data) > 0 {
			err = fmt.Errorf("%w: %.500q", err, diagnostic.data)
		}
	}()
	writer := json.NewEncoder(in)
	if err = writer.Encode([]string{agent, r.model, prompt, r.path}); err != nil {
		return result, err
	}
	s := bufio.NewScanner(out)
	s.Buffer(nil, requestBytes*2)
	for s.Scan() {
		var f frame
		if json.Unmarshal(s.Bytes(), &f) != nil {
			return result, errors.New("invalid guest message")
		}
		if f.Done {
			return f, nil
		}
		data, e := r.exchange(ctx, f.Request)
		if e != nil {
			return result, e
		}
		if err = writer.Encode(data); err != nil {
			return result, err
		}
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	return result, fmt.Errorf("incomplete guest response: %v", s.Err())
}
