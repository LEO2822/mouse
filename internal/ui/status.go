package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
)

func duration(d time.Duration) string {
	s := int(d / time.Second)
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%dm%02ds", s/60, s%60)
}

// Only estimate new bytes. A provider usage report replaces the estimates.
func (t *active) counts() string {
	count := func(total, pending int) string {
		if pending == 0 {
			return fmt.Sprint(total)
		}
		return fmt.Sprintf("~%d", total+(pending+3)/4)
	}
	return " (↑" + count(t.usage.In, t.inputBytes) + " ↓" + count(t.usage.Out, t.outputBytes) + ")"
}

func (t *active) status(w int, now time.Time) string {
	elapsed := now.Sub(t.start)
	state := "Thinking"
	switch {
	case t.stopping:
		state = "Stopping"
	case now.Before(t.retryAt):
		state = "Retrying in " + duration(t.retryAt.Sub(now)+time.Second-time.Nanosecond)
	case t.compacting:
		state = "Compacting"
	case t.approval != nil:
		state = "Asking"
	case t.command != "" || t.waiting:
		state = "Running"
	case t.generating:
		state = "Generating"
	}
	dot := "• "
	if t.approval == nil && elapsed/(500*time.Millisecond)%2 != 0 {
		dot = "  "
	}
	label := state + " (" + duration(elapsed) + ")"
	if t.background > 0 {
		label += fmt.Sprintf(" · %d background", t.background)
	}
	room := inner(w) - len(label)
	counts := t.counts()
	if lipgloss.Width(counts) > room {
		counts = ""
	}
	room -= lipgloss.Width(counts)
	if t.command != "" && t.approval == nil && !t.stopping && room > 6 {
		counts += " · " + clip(t.command, room-3)
	}
	return dot + clip(label, inner(w)) + dim.Render(counts)
}

func (m *App) withContext(status string) string {
	used := m.history.ContextTokens()
	if t := m.turn; t != nil && !t.compacting {
		used = t.contextTokens + (t.pendingBytes+3)/4
	}
	label := fmt.Sprintf("~%d tokens", used)
	style := dim
	if m.Window > 0 {
		pct := 100 * used / m.Window
		label = fmt.Sprintf("~%d%% context", pct)
		if used > 0 && pct == 0 {
			label = "<1% context"
		}
		if pct >= 80 {
			style = warn
		}
	}
	if gap := m.width - 1 - lipgloss.Width(status) - len(label); gap >= 2 {
		return status + strings.Repeat(" ", gap) + style.Render(label)
	}
	return status
}
