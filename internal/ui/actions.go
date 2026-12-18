package ui

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"mouse/internal/agent"
	"mouse/internal/auth"
	"os"
	"strings"
)

func (m *App) load(name, key string, login bool) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.busy = cancel
	m.selectedProvider = name
	return m.connect(ctx, name, key, login)
}

func (m *App) choose(title string, row option) tea.Cmd {
	switch title {
	case providers:
		switch row.id {
		case "key":
			if os.Getenv("OPENROUTER_API_KEY") != "" {
				m.notice = "Unset OPENROUTER_API_KEY to change the saved key"
				m.popup = providerMenu(false)
			} else {
				m.masked = true
			}
		case "login":
			return m.load(auth.Chat, "", true)
		default:
			return m.load(row.id, "", false)
		}
	case models:
		if m.Provider != m.selectedProvider {
			m.Provider = m.selectedProvider
			m.history = agent.NewHistory(m.store.Dir, m.dir, m.Provider)
		}
		m.Model = row.id
		return m.persist("Using " + m.Provider + "  ·  " + row.label)
	case commands:
		switch row.id {
		case "/quit":
			return tea.Quit
		case "/provider":
			m.popup = providerMenu(false)
		case "/model":
			if m.Provider == "" {
				m.popup = providerMenu(true)
			} else {
				return m.load(m.Provider, "", false)
			}
		case "/mode":
			m.popup = modeMenu()
		case "/new":
			m.history = agent.NewHistory(m.store.Dir, m.dir, m.Provider)
			return tea.Println(dim.Render("New session"))
		case "/resume":
			h, e := agent.Resume(m.store.Dir, m.dir, m.Provider)
			if e != nil {
				m.notice = e.Error()
				return nil
			}
			m.history = h
			lines := []string{dim.Render("Resumed session")}
			var tr transcript
			for _, msg := range h.Messages() {
				switch msg.Role {
				case "user":
					lines = append(lines, "", question(msg.Text, m.width), "")
				case "assistant":
					lines = append(lines, replyLines(tr.feed(msg.Text, true, inner(m.width)), m.width)...)
				}
			}
			return tea.Println(strings.Join(lines, "\n"))
		case "/help":
			m.popup = commandMenu()
			return tea.Println(dim.Render("\nenter send   alt+enter newline   esc stop   ctrl+c exit"))
		}
	case modes:
		if row.id == agent.Full {
			m.popup = menu{title: confirm, items: []option{{"no", "Cancel", "Keep current permissions"}, {"yes", "Allow for this session", "Unrestricted Bash"}}}
			return nil
		}
		if m.Mode == row.id {
			return nil
		}
		m.Mode = row.id
		return m.persist("")
	case confirm:
		if row.id == "yes" {
			m.Mode = agent.Full
			return tea.Println(warn.Render("Full access  ·  Bash can change files outside this folder"))
		}
	}
	return nil
}
func (m *App) persist(status string) tea.Cmd {
	if e := m.account.save(); e != nil {
		m.notice = e.Error()
	}
	if status == "" {
		return nil
	}
	return tea.Println("\n  " + dim.Render(clean(status)))
}
