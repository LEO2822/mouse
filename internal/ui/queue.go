package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

const queueLimit = 8

func (m *App) queueLine() string {
	t := m.turn
	if t.approval != nil || t.stopping {
		return ""
	}
	var lines string
	if t.steering != nil {
		label := "Steering · "
		if t.compacting {
			label = "After compaction · ↑ edit · "
		}
		lines = "  " + dim.Render(clip(label+t.steering.text, inner(m.width))) + "\n"
	}
	if len(m.queue) > 0 {
		lines += "  " + dim.Render(clip(fmt.Sprintf("%d queued · ctrl+g edit last · %s", len(m.queue), m.queue[len(m.queue)-1].text), inner(m.width))) + "\n"
	}
	if m.prompt.Value() != "" && !m.stash.open && m.files == nil {
		lines += "  " + dim.Render(clip("enter steer · ctrl+t queue · alt+s stash", inner(m.width))) + "\n"
	}
	return lines
}

func (m *App) followUp(steer bool) {
	text := m.prompt.Value()
	if m.turn.stopping || strings.TrimSpace(text) == "" {
		return
	}
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		m.notice = "Wait for the reply to finish before running a command"
		return
	}
	if steer && m.turn.steering != nil {
		m.notice = "Steering pending · ctrl+t to queue"
		return
	}
	if !steer && len(m.queue) >= queueLimit {
		m.notice = "Queue full · draft kept"
		return
	}
	draft, ok := m.prepare(text)
	if !ok {
		return
	}
	if steer {
		m.turn.steering = &draft
		m.turn.inbox <- agent.FollowUp{Text: draft.text, Files: draft.files}
	} else {
		m.queue = append(m.queue, draft)
	}
	m.files = nil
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
	m.prompt.SetValue(m.queue[last].text)
	m.queue[last] = submission{}
	m.queue = m.queue[:last]
	m.prompts.reset()
	m.notice = ""
}

func (m *App) finishTurn(f finished) tea.Cmd {
	t := m.turn
	printReply := t.finish(f, &m.history, m.width)
	m.turn = nil
	m.notice = ""
	// A late correction or one held during compaction goes first.
	if t.steering != nil {
		m.queue = append([]submission{*t.steering}, m.queue...)
	}

	if len(m.queue) == 0 {
		return printReply
	}
	if !t.saved || time.Now().Before(m.interruptUntil) {
		if m.prompt.Value() == "" {
			m.stash.open = false
			m.prompt.SetValue(m.queue[0].text)
			m.queue = m.queue[1:]
		}
		for _, draft := range m.queue {
			m.prompts.add(draft.text)
		}
		if len(m.queue) > 0 {
			m.notice = "Queue stopped · ↑ recall unsent prompts"
		}
		m.queue = nil
		return printReply
	}
	draft := m.queue[0]
	m.queue[0] = submission{}
	m.queue = m.queue[1:]
	m.prompts.add(draft.text)
	var next tea.Cmd
	m.turn, next = draft.start(m.account, m.width)
	return tea.Sequence(printReply, next)
}
