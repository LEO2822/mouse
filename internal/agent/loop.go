package agent

import (
	"context"
	"errors"
	"time"
)

type Event struct {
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
	Messages      []Message
	Usage         Usage
	Runs          int
	ContextTokens int  `json:",omitempty"`
	Compacted     bool `json:",omitempty"`
}

func (p Provider) Run(ctx context.Context, dir, mode, prompt string, history []Message, inbox <-chan FollowUp, send func(Event)) (t Turn, err error) {
	d := directions{inbox: inbox}
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		cancel()
		for _, j := range d.jobs {
			<-j.done
		}
	}()
	t = Turn{Messages: []Message{{Role: "user", Text: prompt}}}
	for step := 0; step < 16; step++ {
		if ctx.Err() != nil {
			return t, ctx.Err()
		}
		d.collect(&t, send, false)
		if d.pending() {
			defer d.apply(&t, send)()
		}
		reply, u, err := d.complete(ctx, p, append(history, t.Messages...), send)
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
	return t, errors.New("stopped after 16 model requests")
}
