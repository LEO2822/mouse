package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"mouse/internal/agent"
)

type call struct {
	command, failure string
	denied           bool
}

func result(e agent.Event) call {
	c := call{command: strings.TrimSpace(clean(e.Command)), denied: !e.Ran}
	status, _, _ := strings.Cut(e.Result, "\n")
	if e.Ran && status != "exit 0" {
		short, _, _ := strings.Cut(status, " (")
		c.failure = strings.Replace(short, "exit status", "exit", 1)
		if short == "exit status 127" {
			c.failure = "command not found"
		}
	}
	return c
}

func (t *active) callRow(w int) string {
	calls := t.calls
	mark, label, suffix := "● ", "Ran ", " ✓"
	running := t.command != "" && !t.stopping
	if running {
		calls = append(calls, call{command: clean(t.command)})
		label, suffix = "Running ", ""
	}
	if len(calls) == 0 {
		return ""
	}
	name := calls[0].command
	if len(calls) == 1 {
		if calls[0].denied {
			mark, label, suffix = warn.Render("○ "), "Denied ", ""
		} else if calls[0].failure != "" {
			mark, label, suffix = warn.Render("● "), "Failed ", " · "+calls[0].failure
		}
		if lipgloss.Width(label+suffix) >= inner(w) {
			suffix = ""
		}
	} else {
		var issues string
		name, issues = callNames(calls)
		if issues != "" {
			mark, suffix = warn.Render("● "), issues
			if !running {
				label = ""
			}
		}
		suffix = fmt.Sprintf(" · %d calls", len(calls)) + suffix
		if lipgloss.Width(label+suffix) >= inner(w) {
			if issues != "" {
				suffix = issues
			}
			return mark + dim.Render(clip(strings.TrimPrefix(suffix, " · "), inner(w)))
		}
	}
	room := inner(w) - lipgloss.Width(label+suffix)
	if room < 1 {
		return mark + dim.Render(clip(label, inner(w)))
	}
	if room == 1 && lipgloss.Width(name) > 1 {
		name = "…"
	}
	return mark + dim.Render(label) + clip(name, room) + dim.Render(suffix)
}

func callNames(calls []call) (string, string) {
	names := make([]string, len(calls))
	failed, denied := 0, 0
	for i, c := range calls {
		if words := strings.Fields(c.command); len(words) > 0 {
			names[i] = words[0]
		}
		if c.denied {
			denied++
			names[i] += " (denied)"
		} else if c.failure != "" {
			failed++
			names[i] += " (" + c.failure + ")"
		}
	}
	issues := ""
	if failed > 0 {
		issues += fmt.Sprintf(" · %d failed", failed)
	}
	if denied > 0 {
		issues += fmt.Sprintf(" · %d denied", denied)
	}
	return strings.Join(names, ", "), issues
}

// Keep consecutive calls editable until prose resumes or the turn ends.
func (t *active) flushCalls(lines []string, w int) []string {
	if len(t.calls) == 0 {
		return lines
	}
	row := t.callRow(w)
	t.calls = nil
	return append([]string{row, ""}, lines...)
}
