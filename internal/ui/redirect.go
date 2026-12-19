package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

func (t *active) redirect(e agent.Event, w int) tea.Cmd {
	if e.Waiting {
		t.waiting = true
		t.generating = false
		return t.wait
	}
	lines := append(t.rows, replyLines(t.text.feed("", true, inner(w)), w)...)
	lines = t.flushCalls(lines, w)
	t.rows, t.lines, t.tail = nil, nil, nil
	t.command, t.approval, t.generating = "", nil, false
	if len(lines) > 0 && lines[len(lines)-1] != "" {
		lines = append(lines, "")
	}
	switch {
	case e.Steered != "":
		size := len(e.Steered)
		if t.steering != nil {
			size += len(t.steering.files)
		}
		t.pendingBytes += size
		t.inputBytes += size
		t.steering = nil
		t.waiting = false
		lines = append(lines, question(e.Steered, w), "")
	case e.Background:
		t.background++
		lines = append(lines, "  "+dim.Render(clip("Running in background · "+e.Command, inner(w))), "")
	case e.Settled != "":
		t.background--
		t.waiting = false
		t.pendingBytes += len(e.Result)
		status, _, _ := strings.Cut(e.Result, "\n")
		style := dim
		if status != "exit 0" {
			style = warn
		}
		lines = append(lines, "  "+style.Render(clip("Background · "+status+" · "+e.Settled, inner(w))), "")
	}
	return tea.Sequence(tea.Println(strings.Join(lines, "\n")), t.wait)
}
