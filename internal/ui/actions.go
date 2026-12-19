package ui

import (
	"context"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/atotto/clipboard"
	"mouse/internal/agent"
	"mouse/internal/auth"
)

func (m *App) load(name, key string, login bool) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	m.busy = cancel
	m.selectedProvider = name
	m.catalog = nil
	return m.connect(ctx, name, key, login)
}

func (m *App) openEffort() {
	levels := m.catalog[m.Model].Efforts
	if len(levels) == 0 && m.Effort == "" {
		m.popup = menu{}
		m.notice = "This model offers no reasoning levels"
		return
	}
	m.popup = effortMenu(levels, m.Effort)
}

func (m *App) savedEffort(model string) string {
	level := m.Efforts[m.selectedProvider+"/"+model]
	if slices.Contains(m.catalog[model].Efforts, level) {
		return level
	}
	return ""
}

func (m *App) pickModelEffort() {
	query := m.prompt.Value()
	rows := m.popup.filter(query)
	if m.popup.pos >= len(rows) {
		return
	}
	row := rows[m.popup.pos]
	levels := m.catalog[row.id].Efforts
	if len(levels) == 0 {
		return
	}
	current := m.savedEffort(row.id)
	parent := &modelChoice{m.popup, query, row}
	m.popup = effortMenu(levels, current)
	m.popup.parent = parent
	m.prompt.Reset()
}

func (m *App) keepModel() {
	model := m.catalog[m.Model]
	m.Window = model.Context
	m.catalog = map[string]agent.Model{m.Model: model}
}
func (m *App) selectModel(row option, level string) tea.Cmd {
	if m.Provider != m.selectedProvider {
		m.Provider = m.selectedProvider
		m.prompts = promptHistory{}
		m.history = agent.NewHistory(m.store.Dir, m.dir, m.Provider)
	}
	m.Model = row.id
	m.rememberEffort(level)
	m.keepModel()
	return m.persist("Using " + m.Provider + "  ·  " + row.label)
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
	case efforts:
		m.rememberEffort(row.id)
		return m.persist("")
	case models:
		return m.selectModel(row, m.savedEffort(row.id))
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
		case "/effort":
			if m.Provider == "" {
				m.popup = providerMenu(true)
				return nil
			}
			if m.catalog == nil || m.selectedProvider != m.Provider {
				m.popup = menu{title: efforts}
				return m.load(m.Provider, "", false)
			}
			m.openEffort()
		case "/mode":
			m.popup = modeMenu(m.Mode)
		case "/compact":
			if len(m.history.Messages()) == 0 {
				m.notice = "No history to compact"
				return nil
			}
			var cmd tea.Cmd
			m.turn, cmd = submission{text: row.id}.start(m.account, m.width)
			return cmd
		case "/stash":
			m.showStash()
		case "/copy":
			return m.copyReply(clipboard.WriteAll)
		case "/clear":
			// The inline renderer only erases its own rows. Clear the viewport first.
			return tea.Sequence(tea.Raw("\x1b[H\x1b[2J"), tea.ClearScreen)
		case "/new":
			m.prompts = promptHistory{}
			m.history = agent.NewHistory(m.store.Dir, m.dir, m.Provider)
			return tea.Println(note("New session", m.width, dim))
		case "/resume":
			h, e := agent.Resume(m.store.Dir, m.dir, m.Provider)
			if e != nil {
				m.notice = e.Error()
				return nil
			}
			m.history = h
			m.prompts = promptHistory{}
			lines := []string{note("Resumed session", m.width, dim)}
			var tr transcript
			for _, msg := range h.Messages() {
				switch msg.Role {
				case "user":
					m.prompts.add(msg.Text)
					lines = append(lines, "", question(msg.Text, m.width), "")
				case "assistant":
					lines = append(lines, replyLines(tr.feed(msg.Text, true, inner(m.width)), m.width)...)
				}
			}
			return tea.Println(strings.Join(lines, "\n"))
		case "/help":
			m.popup = commandMenu()
			return tea.Println(note("enter send or steer   alt+enter newline   ↑↓ prompt history\nctrl+t queue   ctrl+g edit last queued prompt\nalt+s stash or browse   tab restore   @ attach file\nesc twice to stop   ctrl+c stop or exit", m.width, dim))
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
			return tea.Println(note("Full access  ·  Bash can change files outside this folder", m.width, warn))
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
	return tea.Println(note(status, m.width, dim))
}

type copied struct{ err error }

func (m *App) copyReply(write func(string) error) tea.Cmd {
	reply := m.history.LastReply()
	if reply == "" {
		m.notice = "No reply to copy"
		return nil
	}
	return func() tea.Msg { return copied{write(reply)} }
}
