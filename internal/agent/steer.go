package agent

import "context"

type FollowUp struct{ Text, Files string }

type directions struct {
	maxCommands int
	inbox       <-chan FollowUp
	next        FollowUp
	jobs        []job
	logs        commandLogs
}

func (d *directions) pending() bool {
	if d.next.Text == "" {
		select {
		case d.next = <-d.inbox:
		default:
		}
	}
	return d.next.Text != ""
}

func (d *directions) apply(t *Turn, send func(Event)) func() {
	n := d.next
	d.next = FollowUp{}
	index := len(t.Messages)
	t.Messages = append(t.Messages, Message{Role: "user", Text: n.Text + n.Files})
	send(Event{Steered: n.Text})
	return func() {
		if n.Files != "" {
			t.Messages[index].Text = n.Text
			t.ContextTokens = 0
		}
	}
}

func (d *directions) complete(ctx context.Context, p Provider, h []Message, send func(Event)) (Message, Usage, error) {
	if d.inbox == nil {
		return p.Complete(ctx, h, send)
	}
	req, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan struct{})
	var reply Message
	var usage Usage
	var err error
	go func() {
		defer close(done)
		reply, usage, err = p.Complete(req, h, send)
	}()
	select {
	case <-done:
	case d.next = <-d.inbox:
		cancel()
		<-done
		// An interrupted stream may contain incomplete tool arguments.
		return Message{Role: "assistant", Text: reply.Text}, usage, ctx.Err()
	}
	return reply, usage, err
}
