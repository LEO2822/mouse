package agent

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	DefaultSteps    = 16
	DefaultCommands = 32
)

type Limits struct{ Steps, Commands int }

type Event struct {
	Compacting             bool
	Delta, Command, Result string
	Steered, Settled       string
	Background, Waiting    bool
	Approval               chan bool
	Remaining              int
	Usage                  Usage
	ContextTokens          int
	Ran                    bool
	RetryAt                time.Time
}
type Turn struct {
	summary       string
	covered       int
	Messages      []Message
	Usage         Usage
	Runs          int
	ContextTokens int  `json:",omitempty"`
	Compacted     bool `json:",omitempty"`
}

func (p Provider) Run(ctx context.Context, dir, mode, prompt string, history []Message, inbox <-chan FollowUp, send func(Event)) (t Turn, err error) {
	steps := cmp.Or(p.Limits.Steps, DefaultSteps)
	d := directions{inbox: inbox, maxCommands: p.Limits.Commands}
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		cancel()
		for _, j := range d.jobs {
			<-j.done
		}
		if e := d.logs.close(); e != nil {
			err = errors.Join(err, fmt.Errorf("clean up command logs: %w", e))
		}
	}()
	t = Turn{Messages: []Message{{Role: "user", Text: prompt}}}
	for step := 0; step < steps; step++ {
		if ctx.Err() != nil {
			return t, ctx.Err()
		}
		d.collect(&t, send, false)
		if d.pending() {
			defer d.apply(&t, send)()
		}
		input := t.input(history)
		if len(d.jobs) == 0 && step+1 < steps && p.nearLimit(input, &t) {
			if err := p.summarize(ctx, input, &t, send); err != nil {
				return t, err
			}
			step++
			input = t.input(history)
		}
		reply, u, err := d.complete(ctx, p, input, send)
		if err != nil {
			return t, err
		}
		t.Usage.In += u.In
		t.Usage.Out += u.Out
		t.ContextTokens = u.In + u.Out
		send(Event{Usage: t.Usage, ContextTokens: t.ContextTokens})
		if d.next.Text != "" {
			if reply.Text != "" {
				t.Messages = append(t.Messages, reply)
			}
			continue
		}
		t.Messages = append(t.Messages, reply)
		if len(reply.Calls) == 0 {
			d.collect(&t, send, true)
			if d.next.Text != "" {
				continue
			}
			return t, ctx.Err()
		}
		if err := d.commands(ctx, dir, mode, reply.Calls, &t, send); err != nil {
			return t, err
		}
	}
	return t, fmt.Errorf("model request limit reached (%d)", steps)
}
