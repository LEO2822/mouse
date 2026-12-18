package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

func TestClearKeepsHistory(t *testing.T) {
	m, err := New(t.TempDir(), "project")
	if err != nil {
		t.Fatal(err)
	}
	m.popup = menu{}
	m.prompts.add("hello")
	if err := m.history.Append(agent.Turn{Messages: []agent.Message{{Role: "assistant", Text: "reply"}}}); err != nil {
		t.Fatal(err)
	}
	m.Update(tea.PasteMsg{Content: "/clear"})
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || cmd() != tea.ClearScreen() || len(m.prompts.items) != 1 || len(m.history.Messages()) != 1 || m.prompt.Value() != "" {
		t.Fatal("clear must only change the visible screen")
	}
}
