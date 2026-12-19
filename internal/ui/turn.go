package ui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

type finished struct {
	turn agent.Turn
	err  error
}
type pulse struct{ start time.Time }
type active struct {
	reveal
	cancel                      context.CancelFunc
	events                      chan tea.Msg
	inbox                       chan agent.FollowUp
	steering                    *submission
	background                  int
	waiting                     bool
	start                       time.Time
	retryAt                     time.Time
	text                        transcript
	lines                       []string
	rows                        []string
	tail                        []string
	command                     string
	calls                       []call
	approval                    chan bool
	usage                       agent.Usage
	inputBytes, outputBytes     int
	contextTokens, pendingBytes int
	generating                  bool
	compacting                  bool
	stopping                    bool
	saved                       bool
}

func (t *active) tick() tea.Cmd {
	start := t.start
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return pulse{start} })
}

func (s submission) start(a account, w int) (*active, tea.Cmd) {
	prompt := s.text + s.files
	ctx, cancel := context.WithCancel(context.Background())
	t := &active{cancel: cancel, events: make(chan tea.Msg, 32), start: time.Now(), inputBytes: len(prompt)}
	t.inbox = make(chan agent.FollowUp, 1)
	t.done = ctx.Done()
	t.contextTokens = a.history.ContextTokens()
	t.pendingBytes = len(prompt)
	history := a.history.Messages()
	compact := prompt == "/compact"
	if compact {
		t.compacting = true
		t.inputBytes = 0
		for _, msg := range history {
			t.inputBytes += len(msg.Text)
		}
	}
	launch := func() tea.Msg {
		go func() {
			send := func(e agent.Event) {
				select {
				case t.events <- e:
				case <-ctx.Done():
				}
			}
			if compact {
				turn, err := a.provider().Compact(ctx, history, send)
				t.events <- finished{turn, err}
				return
			}
			turn, err := a.provider().Run(ctx, a.dir, a.Mode, prompt, history, t.inbox, send)
			t.events <- finished{s.forHistory(turn), err}
		}()
		return t.wait()
	}
	return t, tea.Batch(t.tick(), tea.Sequence(tea.Println("\n"+question(s.text, w)+"\n"), launch))
}

func (t *active) prepareTail(w int) {
	t.tail = replyLines(t.text.preview(inner(w)), w)
}

func (t *active) receive(e agent.Event, w, h int) tea.Cmd {
	if t.stopping {
		return t.wait
	}
	t.retryAt = e.RetryAt
	if e.Compacting || e.Usage != (agent.Usage{}) || e.ContextTokens > 0 {
		t.compacting = e.Compacting
	}
	if t.compacting {
		t.outputBytes += len(e.Delta)
		return t.wait
	}
	if e.Steered != "" || e.Background || e.Settled != "" || e.Waiting {
		return t.redirect(e, w)
	}
	if e.Approval != nil {
		t.approval = e.Approval
	}
	if e.Command != "" {
		t.command = e.Command
		if e.Remaining > 1 && e.Approval == nil {
			t.command = fmt.Sprintf("%d parallel calls", e.Remaining)
		}
		t.generating = false
	}
	if e.ContextTokens > 0 {
		t.contextTokens = e.ContextTokens
		t.pendingBytes = 0
	}
	t.pendingBytes += len(e.Delta) + len(e.Result)
	if e.Usage != (agent.Usage{}) {
		t.usage = e.Usage
		t.inputBytes, t.outputBytes = 0, 0
	}
	if e.Result != "" {
		t.inputBytes += len(e.Result)
	}
	if e.Delta != "" {
		t.outputBytes += len(e.Delta)
		if strings.TrimSpace(e.Delta) != "" {
			t.generating = true
		}
	}
	if len(t.calls) > 0 {
		e.Delta = strings.TrimLeft(e.Delta, "\r\n")
		if strings.TrimSpace(e.Delta) == "" {
			e.Delta = ""
		}
	}
	if e.Delta == "" && e.Command == "" && e.Result == "" {
		return t.wait
	}
	wasHeld := t.text.holdRow()
	lines := t.text.feed(e.Delta, e.Command != "", inner(w))
	if !wasHeld || !t.text.holdRow() || len(lines) > 0 || strings.Contains(e.Delta, "\n") {
		t.prepareTail(w)
	}
	t.lines = append(t.lines, lines...)
	t.rows = append(t.rows, replyLines(lines, w)...)
	var output []string
	// Keep the unwrapped text until it moves to terminal scrollback.
	limit := min(16, max(2, h-12))
	if len(t.rows) > limit || e.Command != "" {
		cut := len(t.lines)
		keep := 0
		if e.Command == "" {
			for cut > 0 {
				n := len(replyLines(t.lines[cut-1:cut], w))
				if keep+n > limit/2 {
					break
				}
				keep += n
				cut--
			}
		}
		output = t.rows[:len(t.rows)-keep]
		t.rows = t.rows[len(output):]
		t.lines = t.lines[cut:]
		if e.Command != "" && len(output) > 0 && output[len(output)-1] != "" {
			output = append(output, "")
		}
	}
	if e.Result != "" {
		t.approval = nil
		t.calls = append(t.calls, result(e))
		t.command = ""
		t.waiting = e.Remaining > 0
	}
	if e.Delta != "" {
		output = t.flushCalls(output, w)
	}
	if len(output) > 0 {
		printed := strings.Join(output, "\n")
		if printed == "" {
			printed = " "
		}
		return tea.Sequence(tea.Println(printed), t.wait)
	}
	return t.wait
}

func (t *active) finish(f finished, h *agent.History, w int) tea.Cmd {
	t.cancel()
	tail := t.tail
	if !t.stopping && f.err == nil {
		tail = replyLines(t.text.feed("", true, inner(w)), w)
	}
	lines := append(t.rows, tail...)
	lines = t.flushCalls(lines, w)
	counts := usage(f.turn.Usage.In, f.turn.Usage.Out)
	if counts == "" || t.stopping || f.err != nil {
		counts = t.counts()
	}
	summary := duration(time.Since(t.start)) + counts
	if f.turn.Runs > 0 {
		noun := "command"
		if f.turn.Runs != 1 {
			noun += "s"
		}
		summary = fmt.Sprintf("Ran %d %s · ", f.turn.Runs, noun) + summary
	}
	if t.stopping {
		summary = "Stopped  ·  " + summary
	} else if f.err != nil {
		lines = append(lines, replyLines([]string{warn.Render(clean(f.err.Error()))}, w)...)
	} else if err := h.Append(f.turn); err != nil {
		lines = append(lines, replyLines([]string{warn.Render("History not saved: " + clean(err.Error()))}, w)...)
	} else {
		t.saved = true
		if f.turn.Compacted {
			summary = "Context compacted · " + summary
		}
	}
	if len(lines) > 0 && lines[len(lines)-1] != "" {
		lines = append(lines, "")
	}
	lines = append(lines, "  "+dim.Render(clip(summary, inner(w))))
	return tea.Println(strings.Join(lines, "\n"))
}

func (t *active) allow(w, h int) bool {
	return len(strconv.QuoteToASCII(t.command)) <= max(0, h-13)*max(0, w-6)
}
func (t *active) display(w, h int) string {
	if t.approval != nil {
		label := "ctrl+y allow once    n deny    esc twice to stop"
		if len(label) > inner(w) {
			label = "ctrl+y allow   n deny"
			if len(label) > inner(w) {
				label = "ctrl+y / n"
			}
		}
		command := strconv.QuoteToASCII(t.command)
		if !t.allow(w, h) {
			label = "Resize to review or press n to deny."
			if len(label) > inner(w) {
				label = "Resize or n to deny"
			}
			command = clip(command, w-5)
		}
		question := "Run outside the sandbox?"
		if len(question) > inner(w) {
			question = "Unsandboxed Bash?"
		}
		parts := []string{t.status(w, time.Now()), "  " + warn.Render(clip(question, inner(w)))}
		for len(command) > 0 {
			n := min(inner(w), len(command))
			parts = append(parts, "  "+bold.Render(command[:n]))
			command = command[n:]
		}
		return strings.Join(parts, "\n") + "\n  " + dim.Render(clip(label, inner(w))) + "\n"
	}
	rows := append(slices.Clip(t.rows), t.tail...)
	body := ""
	if row := t.callRow(w); row != "" && t.command == "" {
		body = row + "\n\n"
	}
	if len(rows) > 0 {
		body = strings.Join(rows[max(0, len(rows)-max(1, h-11)):], "\n") + "\n\n"
	}
	return body + t.status(w, time.Now()) + "\n"
}
