package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"mouse/internal/agent"
	"mouse/internal/ui"
)

type result struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
	Reply    string `json:"reply,omitempty"`
	Error    string `json:"error,omitempty"`
	Commands int    `json:"commands"`
	Input    int    `json:"input_tokens"`
	Output   int    `json:"output_tokens"`
	Duration int64  `json:"duration_ms"`
}

func runOnce(ctx context.Context, root, dir string, limits agent.Limits, full bool, timeout time.Duration, in io.Reader, out io.Writer) error {
	const maxPrompt = 1 << 20
	data, err := io.ReadAll(io.LimitReader(in, maxPrompt+1))
	if err != nil {
		return err
	}
	if len(data) > maxPrompt || strings.TrimSpace(string(data)) == "" {
		return errors.New("expected a nonempty prompt up to 1 MiB on stdin")
	}
	p, err := ui.SavedProvider(root, dir)
	if err != nil {
		return err
	}
	p.Limits = limits
	mode := agent.Auto
	if full {
		mode = agent.Full
	}
	ctx, release := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer release()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	start := time.Now()
	turn, err := p.Run(ctx, dir, mode, string(data), nil, nil, func(e agent.Event) {
		if e.Approval != nil {
			stop(errors.New("Bash needs approval, unattended run stopped"))
		}
	})
	r := result{
		Provider: p.Name, Model: p.Model, Effort: p.Effort,
		Commands: turn.Runs, Input: turn.Usage.In, Output: turn.Usage.Out,
		Duration: time.Since(start).Milliseconds(),
	}
	if err != nil {
		if cause := context.Cause(ctx); cause != nil {
			err = cause
		}
		r.Error = err.Error()
	} else {
		r.Reply = turn.Messages[len(turn.Messages)-1].Text
	}
	if writeErr := json.NewEncoder(out).Encode(r); writeErr != nil {
		return writeErr
	}
	return err
}
