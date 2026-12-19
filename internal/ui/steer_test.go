package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

func TestSteerBeforeQueue(t *testing.T) {
	m := queueApp(t)
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.prompt.SetValue("later")
	m.Update(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	m.prompt.SetValue("redirect")
	m.Update(enter)
	if len(m.queue) != 1 || m.turn.steering == nil || !strings.Contains(m.View().Content, "Steering · redirect") {
		t.Fatal(m.View())
	}
	msg := <-m.turn.inbox
	if msg.Text != "redirect" {
		t.Fatal(msg)
	}
	m.prompt.SetValue("keep this")
	m.Update(agent.Event{Steered: msg.Text})
	if m.turn.steering != nil || m.prompts.items[0] != "redirect" {
		t.Fatal(m.View())
	}
	m.Update(finished{turn: agent.Turn{Messages: []agent.Message{{Role: "assistant", Text: "ok"}}}})
	if m.prompts.items[1] != "later" || m.prompt.Value() != "keep this" {
		t.Fatal(m.View())
	}
	m.turn.cancel()
}

func TestPendingSteering(t *testing.T) {
	m := queueApp(t)
	m.turn.compacting = true
	m.prompt.SetValue("redirect")
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.Update(enter)
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.prompt.Value() != "redirect" || m.turn.steering != nil || len(m.turn.inbox) > 0 {
		t.Fatal(m.View())
	}
	m.Update(enter)
	m.prompt.SetValue("later")
	m.followUp(false)
	m.Update(finished{turn: agent.Turn{Compacted: true, Messages: []agent.Message{{Role: "assistant", Text: "summary"}}}})
	if m.turn == nil || m.prompts.items[0] != "redirect" || len(m.queue) != 1 {
		t.Fatal(m.View())
	}
	m.turn.cancel()
}
