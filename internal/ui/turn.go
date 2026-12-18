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
	rows     []string
	next     tea.Msg
	command  string
	approval chan bool
	usage    agent.Usage
	stopping bool
}

func (t *active) tick() tea.Cmd {
	start := t.start
	return tea.Tick(160*time.Millisecond, func(time.Time) tea.Msg { return pulse{start} })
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

func startTurn(a account, prompt string) (*active, tea.Cmd) {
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
	return t, tea.Batch(t.tick(), tea.Sequence(tea.Println("\n"+dim.Render("│ ")+bold.Render(clean(prompt))+"\n"), launch))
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
	lines := t.text.feed(e.Delta, e.Command != "", w)
	if e.Result != "" {
		status := strings.SplitN(e.Result, "\n", 2)[0]
		label := mint.Render("● ") + "Ran "
		if !e.Ran {
			label = warn.Render("○ ") + "Denied "
		} else if status != "exit 0" {
			label = warn.Render("● ") + "Failed "
		}
		line := label + dim.Render(clip(e.Command, w-12))
		if e.Ran && status != "exit 0" {
			line += "  " + dim.Render(status)
		}
		lines = append(lines, line)
		t.command = ""
	}
	for _, line := range lines {
		t.rows = append(t.rows, strings.Split(lipgloss.Wrap(line, max(1, w-2), ""), "\n")...)
	}
	// Only move stable batches to scrollback. Keep the active block editable.
	limit := min(16, max(2, h-12))
	if len(t.rows) > limit || (e.Command != "" && len(t.rows) > 0) {
		cut := len(t.rows)
		if e.Command == "" {
			cut -= limit / 2
		}
		printed := strings.Join(t.rows[:cut], "\n")
		t.rows = append([]string(nil), t.rows[cut:]...)
		if printed == "" {
			printed = " "
		}
		return tea.Sequence(tea.Println(printed), t.wait)
	}
	return t.wait
}

func (t *active) finish(f finished, h *agent.History, w int) tea.Cmd {
	t.cancel()
	lines := append(t.rows, t.text.feed("", true, w)...)
	summary := fmt.Sprintf("%.1fs", time.Since(t.start).Seconds()) + usage(f.turn.Usage.In, f.turn.Usage.Out)
	if f.turn.Runs > 0 {
		summary = fmt.Sprintf("Bash × %d  ·  ", f.turn.Runs) + summary
	}
	if t.stopping {
		summary = "Stopped  ·  " + summary
	} else if f.err != nil {
		lines = append(lines, warn.Render(clean(f.err.Error())))
	} else if err := h.Append(f.turn); err != nil {
		lines = append(lines, warn.Render("History not saved: "+clean(err.Error())))
	}
	lines = append(lines, "", dim.Render(summary))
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
		return warn.Render("Run outside the sandbox?") + "\n" + bold.Width(max(1, w-3)).Render(command) + "\n" + dim.Render(label) + "\n"
	}
	elapsed := time.Since(t.start)
	spinner := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	state := "Generating"
	if t.command != "" {
		state = "Running " + clip(t.command, max(8, w-42))
	}
	if t.stopping {
		state = "Stopping"
	}
	body := t.text.live(w)
	if len(t.rows) > 0 {
		body = strings.Join(t.rows, "\n") + "\n" + body
	}
	if body != "" {
		body += "\n"
	}
	return body + accent.Render(spinner[int(elapsed/(160*time.Millisecond))%len(spinner)]) + dim.Render(fmt.Sprintf(" %s  %ds%s  ·  esc stop", state, int(elapsed.Seconds()), usage(t.usage.In, t.usage.Out))) + "\n"
}
