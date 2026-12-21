package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"strings"
)

const (
	maxParallel = 4
	skipped     = "Skipped after user correction."
)

type bashInput struct {
	Command         string `json:"command"`
	IndependentRead bool   `json:"independent_read"`
}

func parseCommands(calls []Call) ([]bashInput, error) {
	inputs := make([]bashInput, len(calls))
	for i, c := range calls {
		err := json.Unmarshal([]byte(c.Args), &inputs[i])
		cmd := inputs[i].Command
		if err != nil || strings.TrimSpace(cmd) == "" || len(cmd) > 32768 || strings.ContainsRune(cmd, 0) {
			return nil, errors.New("invalid Bash command")
		}
	}
	return inputs, nil
}

func (d *directions) commands(ctx context.Context, dir, mode string, calls []Call, t *Turn, send func(Event)) error {
	inputs, err := parseCommands(calls)
	if err != nil {
		return err
	}
	maxCommands := cmp.Or(d.maxCommands, DefaultCommands)
	isolated := mode == Auto && isolation()
	review := !isolated && mode != Full
	for i := 0; i < len(calls); {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(d.jobs) > 0 && !d.pending() {
			d.collect(t, send, false)
			if len(d.jobs) == maxParallel {
				d.collect(t, send, true)
			}
		}
		if d.pending() {
			for _, c := range calls[i:] {
				t.Messages = append(t.Messages, Message{Role: "tool", ResultID: c.ID, Text: skipped})
			}
			break
		}
		if t.Runs >= maxCommands {
			return errors.New("command limit reached")
		}
		cmd := inputs[i].Command
		if review && !d.ask(ctx, cmd, send) {
			result := "Denied by user. Do not retry."
			if d.next.Text != "" {
				result = skipped
			}
			send(Event{Command: cmd, Result: result})
			t.Messages = append(t.Messages, Message{Role: "tool", ResultID: calls[i].ID, Text: result})
			i++
			continue
		}

		// A read hint affects scheduling only. Each process keeps its own
		// permissions, output, deadline and result ID.
		limit := min(maxParallel-len(d.jobs), maxCommands-t.Runs, len(calls)-i)
		batch := make([]job, 0, limit)
		for _, input := range inputs[i : i+limit] {
			if len(batch) > 0 && (!input.IndependentRead || d.pending() || ctx.Err() != nil) {
				break
			}
			send(Event{Command: input.Command, Remaining: len(batch) + 1})
			batch = append(batch, startJob(ctx, dir, input.Command, isolated, d.logs.dir))
			if review || !input.IndependentRead {
				break
			}
		}
		// Only this goroutine touches steering, approval prompts and history.
		for k, j := range batch {
			result, ran := d.finishJob(ctx, dir, j, send)
			if ran {
				t.Runs++
			}
			background := ran && d.next.Text != ""
			if background {
				d.jobs[len(d.jobs)-1].index = len(t.Messages)
			}
			if !ran && d.next.Text != "" {
				result = skipped
			}
			send(Event{Command: j.command, Result: result, Ran: ran, Background: background, Remaining: len(batch) - k - 1})
			t.Messages = append(t.Messages, Message{Role: "tool", ResultID: calls[i].ID, Text: result})
			i++
		}
	}
	return ctx.Err()
}
