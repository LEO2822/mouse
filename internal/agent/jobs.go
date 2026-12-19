package agent

import "context"

type commandOutput struct {
	text string
	err  error
}

type job struct {
	index    int
	command  string
	isolated bool
	done     <-chan commandOutput
}

// Only an already authorized invocation may continue in the background.
// Any retry outside the sandbox still needs a foreground permission check.
func (d *directions) execute(ctx context.Context, dir, cmd string, isolated bool) (string, error) {
	if d.inbox == nil {
		return run(ctx, dir, cmd, isolated)
	}
	done := make(chan commandOutput, 1)
	go func() {
		out, err := run(ctx, dir, cmd, isolated)
		done <- commandOutput{out, err}
	}()
	select {
	case r := <-done:
		return r.text, r.err
	case d.next = <-d.inbox:
		d.jobs = append(d.jobs, job{command: cmd, isolated: isolated, done: done})
		return "", nil
	}
}

// Keep one tool result per call. Replace the placeholder when Bash exits.
func (d *directions) collect(t *Turn, send func(Event), wait bool) {
	for i := 0; i < len(d.jobs); {
		j := d.jobs[i]
		var r commandOutput
		select {
		case r = <-j.done:
		default:
			if !wait {
				i++
				continue
			}
			send(Event{Waiting: true})
			select {
			case r = <-j.done:
			case d.next = <-d.inbox:
				return
			}
		}
		text := commandResult(r.text, r.err, j.isolated)
		t.Messages[j.index].Text = text
		t.ContextTokens = 0
		send(Event{Settled: j.command, Result: text, Ran: true})
		d.jobs = append(d.jobs[:i], d.jobs[i+1:]...)
	}
}
