package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

type Event struct {
	Delta, Command, Result string
	Approval               chan bool
	Usage                  Usage
	Ran                    bool
}
type Turn struct {
	Messages []Message
	Usage    Usage
	Runs     int
}

func (p Provider) Run(ctx context.Context, dir, mode, prompt string, history []Message, send func(Event)) (Turn, error) {
	t := Turn{Messages: []Message{{Role: "user", Text: prompt}}}
	ask := func(command string) bool {
		answer := make(chan bool, 1)
		send(Event{Command: command, Approval: answer})
		select {
		case ok := <-answer:
			return ok
		case <-ctx.Done():
			return false
		}
	}
	for step := 0; step < 16; step++ {
		if ctx.Err() != nil {
			return t, ctx.Err()
		}
		reply, u, err := p.Complete(ctx, append(history, t.Messages...), func(s string) { send(Event{Delta: s}) })
		if err != nil {
			return t, err
		}
		t.Usage.In += u.In
		t.Usage.Out += u.Out
		send(Event{Usage: t.Usage})
		t.Messages = append(t.Messages, reply)
		if len(reply.Calls) == 0 {
			return t, nil
		}
		for _, c := range reply.Calls {
			var input struct{ Command string }
			if json.Unmarshal([]byte(c.Args), &input) != nil || strings.TrimSpace(input.Command) == "" || len(input.Command) > 32768 || strings.ContainsRune(input.Command, 0) {
				return t, errors.New("invalid Bash command")
			}
			if t.Runs >= 32 {
				return t, errors.New("command limit reached")
			}
			send(Event{Command: input.Command})
			result, ran := bash(ctx, dir, mode, input.Command, ask)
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
