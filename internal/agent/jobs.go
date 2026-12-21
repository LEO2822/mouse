package agent

import "context"

type commandOutput struct {
	output
	err error
}

type job struct {
	index    int
	command  string
	isolated bool
	done     <-chan commandOutput
}

// Only an already authorized invocation may continue in the background.
// Any retry outside the sandbox still needs a foreground permission check.
func startJob(ctx context.Context, dir, cmd string, isolated bool, logDir string) job {
	done := make(chan commandOutput, 1)
	go func() {
		out, err := run(ctx, dir, cmd, isolated, logDir)
		done <- commandOutput{out, err}
	}()
	return job{command: cmd, isolated: isolated, done: done}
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
		text := r.result(j.isolated, &d.logs)
		t.Messages[j.index].Text = text
		t.ContextTokens = 0
		send(Event{Settled: j.command, Result: text, Ran: true})
		d.jobs = append(d.jobs[:i], d.jobs[i+1:]...)
	}
}
