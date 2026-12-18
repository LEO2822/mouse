package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"mouse/internal/agent"
)

type finished struct {
	turn agent.Turn
	err  error
}
type pulse struct{ start time.Time }
type active struct {
	cancel   context.CancelFunc
	events   chan tea.Msg
	start    time.Time
	text     transcript
	lines    []string
	rows     []string
	next     tea.Msg
	command  string
	approval chan bool
	usage    agent.Usage
	stopping bool
}

func (t *active) tick() tea.Cmd {
	start := t.start
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return pulse{start} })
}

// Only one wait command is active. Keep tool and completion events in order.
func (t *active) wait() tea.Msg {
	if t.next != nil {
		msg := t.next
		t.next = nil
		return msg
	}
	msg := <-t.events
	e, ok := msg.(agent.Event)
	if !ok || e.Delta == "" {
		return msg
	}
	frame := time.NewTimer(24 * time.Millisecond)
	defer frame.Stop()
	var text strings.Builder
	text.WriteString(e.Delta)
	for text.Len() < 4096 {
		select {
		case <-frame.C:
			return agent.Event{Delta: text.String()}
		case msg := <-t.events:
			part, ok := msg.(agent.Event)
			if !ok || part.Delta == "" {
				t.next = msg
				return agent.Event{Delta: text.String()}
			}
			text.WriteString(part.Delta)
		}
	}
	return agent.Event{Delta: text.String()}
}

func startTurn(a account, prompt string, w int) (*active, tea.Cmd) {
	ctx, cancel := context.WithCancel(context.Background())
	t := &active{cancel: cancel, events: make(chan tea.Msg, 32), start: time.Now()}
	history := a.history.Messages()
	launch := func() tea.Msg {
		go func() {
			turn, err := a.provider().Run(ctx, a.dir, a.Mode, prompt, history, func(e agent.Event) {
				select {
				case t.events <- e:
				case <-ctx.Done():
				}
			})
			t.events <- finished{turn, err}
		}()
		return t.wait()
	}
	return t, tea.Batch(t.tick(), tea.Sequence(tea.Println("\n"+question(prompt, w)+"\n"), launch))
}

func (t *active) receive(e agent.Event, w, h int) tea.Cmd {
	if t.stopping {
		return t.wait
	}
	if e.Approval != nil {
		t.approval = e.Approval
	}
	if e.Command != "" {
		t.command = e.Command
	}
	if e.Usage != (agent.Usage{}) {
		t.usage = e.Usage
	}
	lines := t.text.feed(e.Delta, e.Command != "", inner(w))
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
		status := strings.SplitN(e.Result, "\n", 2)[0]
		label, mark := "Ran", dim.Render("● ")
		suffix := ""
		if !e.Ran {
			label, mark = "Denied", warn.Render("○ ")
		} else if status != "exit 0" {
			label, mark = "Failed", warn.Render("● ")
			short, _, _ := strings.Cut(status, " (")
			suffix = "  ·  " + strings.Replace(short, "exit status", "exit", 1)
			if short == "exit status 127" {
				suffix = "  ·  command not found"
			}
		}
		room := inner(w) - lipgloss.Width(label+suffix) - 1
		if room < 8 {
			suffix = ""
			room = inner(w) - len(label) - 1
		}
		output = append(output, mark+dim.Render(label+" ")+clip(e.Command, room)+dim.Render(suffix), "")
		t.command = ""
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
	lines := append(t.rows, replyLines(t.text.feed("", true, inner(w)), w)...)
	summary := fmt.Sprintf("%.1fs", time.Since(t.start).Seconds()) + usage(f.turn.Usage.In, f.turn.Usage.Out)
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
		label := "ctrl+y allow once    n deny    esc stop"
		command := strconv.QuoteToASCII(t.command)
		if !t.allow(w, h) {
			label = "Too long to review. Resize or press n to deny."
			command = clip(command, w-5)
		}
		parts := []string{"  " + warn.Render("Run outside the sandbox?")}
		for len(command) > 0 {
			n := min(inner(w), len(command))
			parts = append(parts, "  "+bold.Render(command[:n]))
			command = command[n:]
		}
		return strings.Join(parts, "\n") + "\n  " + dim.Render(label) + "\n"
	}
	elapsed := time.Since(t.start)
	state := "Generating"
	if t.command != "" {
		state = "Running " + clip(t.command, max(8, w-42))
	}
	if t.stopping {
		state = "Stopping"
	}
	rows := append([]string(nil), t.rows...)
	rows = append(rows, replyLines(t.text.preview(inner(w)), w)...)
	body := ""
	if len(rows) > 0 {
		body = strings.Join(rows[max(0, len(rows)-max(1, h-11)):], "\n") + "\n\n"
	}
	info := fmt.Sprintf("%s (%ds)%s", state, int(elapsed.Seconds()), usage(t.usage.In, t.usage.Out))
	if lipgloss.Width(info)+16 < w {
		info += "  ·  esc stop"
	}
	return body + "  " + dim.Render(clip(info, inner(w))) + "\n"
}
