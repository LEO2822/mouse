package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type Event struct {
	Delta, Command, Result string
	Steered                string
	Approval               chan bool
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
	t = Turn{Messages: []Message{{Role: "user", Text: prompt}}}
	for step := 0; step < 16; step++ {
		if ctx.Err() != nil {
			return t, ctx.Err()
		}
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
			return t, nil
		}
		for _, c := range reply.Calls {
			if d.pending() {
				t.Messages = append(t.Messages, Message{Role: "tool", ResultID: c.ID, Text: "Skipped after user correction."})
				continue
			}
			var input struct{ Command string }
			if json.Unmarshal([]byte(c.Args), &input) != nil || strings.TrimSpace(input.Command) == "" || len(input.Command) > 32768 || strings.ContainsRune(input.Command, 0) {
				return t, errors.New("invalid Bash command")
			}
			if t.Runs >= 32 {
				return t, errors.New("command limit reached")
			}
			result, ran := bash(ctx, dir, mode, input.Command, send)
			if ctx.Err() != nil {
				return t, ctx.Err()
			}
			if ran {
				t.Runs++
			}
			send(Event{Command: input.Command, Result: result, Ran: ran})
			t.Messages = append(t.Messages, Message{Role: "tool", ResultID: c.ID, Text: result})
		}
	}
	return t, errors.New("stopped after 16 model requests")
}
