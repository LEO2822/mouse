package bench

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

//go:embed guest.py
var guestScript string

var paths = map[string]string{"mouse": "/v1/responses", "codex": "/v1/responses", "claude": "/v1/messages"}
var errTimeout = errors.New("attempt timeout")

type frame struct {
	Request, Source []byte
	Ready, Done     bool
	ProtocolError   bool
	Exit            int
	Log             string
}

func (r *relay) solve(ctx context.Context, bin, agent, prompt string) (result frame, err error) {
	if strings.Contains(bin, ",") || paths[agent] == "" {
		return result, errors.New("invalid guest configuration")
	}
	r.usage = usage{}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	boot := time.AfterFunc(time.Minute, func() { cancel(errors.New("guest startup timeout")) })
	defer boot.Stop()
	cmd, cleanup := virtualMachine(ctx, guestScript, "--tmpfs", "/home:size=256m", "--mount", "type=bind,source="+bin+",target=/opt/bench,readonly")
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
			cancel(err)
		}
		shutdown := time.AfterFunc(15*time.Second, func() { cancel(errors.New("guest shutdown timeout")) })
		wait := cmd.Wait()
		shutdown.Stop()
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		if e := cleanup(); e != nil {
			err = e
		} else if err == nil && wait != nil {
			err = fmt.Errorf("guest: %w %.500q", wait, diagnostic.data)
		} else if err != nil && len(diagnostic.data) > 0 {
			err = fmt.Errorf("%w: %.500q", err, diagnostic.data)
		}
	}()
	writer := json.NewEncoder(in)
	if err = writer.Encode([]string{agent, r.model, prompt, paths[agent]}); err != nil {
		return result, err
	}
	s := bufio.NewScanner(out)
	s.Buffer(nil, requestBytes*2)
	var hello frame
	if !s.Scan() || json.Unmarshal(s.Bytes(), &hello) != nil || !hello.Ready {
		return result, errors.New("guest did not become ready")
	}
	boot.Stop()
	start := time.Now()
	var relayTime time.Duration
	timer := time.AfterFunc(5*time.Minute, func() { cancel(errTimeout) })
	defer func() {
		timer.Stop()
		r.DurationMS = time.Since(start).Milliseconds()
		r.RelayMS = relayTime.Milliseconds()
	}()
	if err = writer.Encode(true); err != nil {
		return result, err
	}
	for s.Scan() {
		var f frame
		if json.Unmarshal(s.Bytes(), &f) != nil {
			return result, errors.New("invalid guest message")
		}
		if f.ProtocolError {
			return result, errors.New("unsupported guest protocol")
		}
		if f.Done {
			return f, nil
		}
		if !timer.Stop() {
			return result, errTimeout
		}
		begin := time.Now()
		data, e := r.exchange(ctx, f.Request)
		relayTime += time.Since(begin)
		timer.Reset(5*time.Minute + relayTime - time.Since(start))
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
