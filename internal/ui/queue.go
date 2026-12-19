package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

const queueLimit = 8

func (m *App) queueLine() string {
	if len(m.queue) == 0 || m.turn.approval != nil {
		return ""
	}
	return "  " + dim.Render(clip(fmt.Sprintf("%d queued · ctrl+g edit last · %s", len(m.queue), m.queue[len(m.queue)-1]), inner(m.width))) + "\n"
}

func (m *App) enqueue() {
	text := m.prompt.Value()
	if m.turn.stopping || strings.TrimSpace(text) == "" {
		return
	}
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		m.notice = "Wait for the reply to finish before running a command"
		return
	}
	if len(m.queue) >= queueLimit {
		m.notice = "Queue full · draft kept"
		return
	}
	m.queue = append(m.queue, text)
	m.prompts.reset()
	m.prompt.Reset()
	m.notice = ""
}

func (m *App) editQueued() {
	if m.prompt.Value() != "" {
		m.notice = "Clear the draft to edit a queued prompt"
		return
	}
	last := len(m.queue) - 1
	m.prompt.SetValue(m.queue[last])
	m.queue[last] = ""
	m.queue = m.queue[:last]
	m.prompts.reset()
	m.notice = ""
}

func (m *App) finishTurn(f finished) tea.Cmd {
	t := m.turn
	printReply := t.finish(f, &m.history, m.width)
	m.turn = nil
	m.notice = ""
	if len(m.queue) == 0 {
		return printReply
	}
	if !t.saved || time.Now().Before(m.interruptUntil) {
		if m.prompt.Value() == "" {
			m.prompt.SetValue(m.queue[0])
			m.queue = m.queue[1:]
		}
		for _, text := range m.queue {
			m.prompts.add(text)
		}
		if len(m.queue) > 0 {
			m.notice = "Queue stopped · ↑ recall unsent prompts"
		}
		m.queue = nil
		return printReply
	}
	text := m.queue[0]
	m.queue[0] = ""
	m.queue = m.queue[1:]
	m.prompts.add(text)
	var next tea.Cmd
	m.turn, next = startTurn(m.account, text, m.width)
	return tea.Sequence(printReply, next)
}
