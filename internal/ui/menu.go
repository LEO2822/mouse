package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"mouse/internal/agent"
	"mouse/internal/auth"
)

const (
	providers = "Choose a provider"
	models    = "Models"
	efforts   = "Reasoning effort"
	modes     = "Permissions"
	commands  = "Commands"
	confirm   = "Allow full access?"
)

type option struct{ id, label, hint string }
type modelChoice struct {
	picker menu
	query  string
	model  option
}
type menu struct {
	title   string
	caption string
	items   []option
	pos     int
	parent  *modelChoice
}

func providerMenu(first bool) menu {
	m := menu{title: providers, items: []option{
		{auth.Router, "OpenRouter", "Use an API key"},
		{auth.Chat, "Continue with ChatGPT", "Use your plan"},
	}}
	if !first {
		m.items = append(m.items, option{"key", "Change API key", "OpenRouter"}, option{"login", "Sign in again", "ChatGPT"})
	}
	return m
}
func commandMenu() menu {
	return menu{title: commands, items: []option{
		{"/model", "/model", "Choose a model"},
		{"/effort", "/effort", "Change reasoning effort"},
		{"/provider", "/provider", "Connect or switch accounts"},
		{"/mode", "/mode", "Change Bash permissions"},
		{"/stash", "/stash", "Restore a saved draft"},
		{"/copy", "/copy", "Copy the last reply as Markdown"},
		{"/clear", "/clear", "Clear the screen, keep the session"},
		{"/new", "/new", "Start a new session"},
		{"/resume", "/resume", "Load the last session here"},
		{"/compact", "/compact", "Summarize history with the model"},
		{"/help", "/help", "Keyboard shortcuts"},
		{"/quit", "/quit", "Close Mouse"},
	}}
}
func effortMenu(levels []string, current string) menu {
	m := menu{title: efforts, items: []option{{"", "Default", "Let the model decide"}}}
	labels := map[string]string{"none": "None", "minimal": "Minimal", "low": "Low", "medium": "Medium", "high": "High", "xhigh": "Extra high", "max": "Max"}
	for _, id := range levels {
		label := labels[id]
		if label == "" {
			label = strings.ToUpper(id[:1]) + id[1:]
		}
		m.items = append(m.items, option{id, label, ""})
		if id == current {
			m.pos = len(m.items) - 1
		}
	}
	m.items[m.pos].hint = "✓ " + m.items[m.pos].hint
	return m
}

func modeMenu(current string) menu {
	m := menu{title: modes, items: []option{
		{agent.Restricted, "Restricted", "Ask before every command"},
		{agent.Auto, "Auto", "Read-only on macOS, otherwise ask"},
		{agent.Full, "Full access", "Run without asking"},
	}}
	for i, row := range m.items {
		if row.id == current {
			m.pos = i
			m.items[i].label += " ✓"
		}
	}
	return m
}
func modelMenu(list []agent.Model, current string) menu {
	m := menu{title: models}
	for i, v := range list {
		hint := ""
		if v.Context > 0 {
			hint = fmt.Sprintf("%dK context", v.Context/1000)
		}
		if len(v.Efforts) > 0 {
			hint = strings.TrimSpace(hint + "  → effort")
		}
		if v.ID == current {
			m.pos = i
			hint += "  ✓"
		}
		m.items = append(m.items, option{v.ID, v.Label, hint})
	}
	return m
}
func (m menu) filter(query string) []option {
	if query == "" || query == "/" {
		return m.items
	}
	var rows []option
	for _, row := range m.items {
		if m.title == commands && row.id == query {
			return []option{row}
		}
		if strings.Contains(strings.ToLower(row.label+" "+row.id), strings.ToLower(query)) {
			rows = append(rows, row)
		}
	}
	return rows
}
func (m *menu) move(by, count int) {
	if count > 0 {
		m.pos = (m.pos + by + count) % count
	}
}
func (m menu) render(query string, w, h int) string {
	rows := m.filter(query)
	available := min(8, len(m.items), max(1, h-10))
	n := min(available, len(rows))
	start := min(max(0, m.pos-n/2), len(rows)-n)
	end := start + n
	width := 0
	for _, o := range m.items {
		width = max(width, lipgloss.Width(o.label))
	}
	width = min(width, max(8, w-6))
	if w >= 36 {
		width = min(width, w-20)
	}
	rule := lipgloss.NewStyle().Foreground(lipgloss.Color("238")).Render(strings.Repeat("─", max(1, w-1)))
	title := m.title
	if m.parent != nil {
		title += " · " + m.parent.model.label
	}
	if m.title == models {
		if m.caption != "" {
			title += " · " + m.caption
		}
		title += fmt.Sprintf("   %d/%d", min(len(rows), m.pos+1), len(rows))
	}
	lines := []string{rule, dim.Render(clip(title, w-1))}
	if h >= 15 {
		lines = append(lines, "")
	}
	if len(rows) == 0 {
		lines = append(lines, "  No matches")
	}
	for i := start; i < end; i++ {
		row := rows[i]
		label := clip(row.label, width)
		hint := ""
		if row.hint != "" && width+8 < w {
			hint = strings.Repeat(" ", width-lipgloss.Width(label)+2) + clip(row.hint, w-width-6)
		}
		if i == m.pos {
			lines = append(lines, accent.Render("› ")+bold.Render(label)+hint)
		} else {
			lines = append(lines, dim.Render("  "+label+hint))
		}
	}
	for i := max(n, 1); i < available; i++ {
		lines = append(lines, "")
	}
	keys := "↑↓ navigate    enter use    esc close"
	if m.title == models {
		keys = "type to filter    " + keys
	} else if m.parent != nil {
		keys = "↑↓ move   ← back   enter use   esc back"
	}
	if len([]rune(keys)) >= w {
		keys = "↑↓ move  ↵ use  esc back"
	}
	return strings.Join(append(lines, rule, dim.Render(clip(keys, w-1))), "\n")
}
