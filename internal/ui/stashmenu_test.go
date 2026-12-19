package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

func TestStashKeys(t *testing.T) {
	m := queueApp(t)
	key := func(code rune, mod tea.KeyMod) { m.Update(tea.KeyPressMsg{Code: code, Mod: mod}) }
	for _, text := range []string{"first\n@notes.txt", "second"} {
		m.Update(tea.PasteMsg{Content: text})
		key('s', tea.ModAlt)
		if m.prompt.Value() != "" || len(m.queue) > 0 {
			t.Fatal(m.View())
		}
	}
	if !strings.Contains(m.View().Content, "Stash 2") {
		t.Fatal(m.View())
	}
	key('s', tea.ModCtrl)
	key(tea.KeyDown, 0)
	m.Update(tea.PasteMsg{Content: "ignored"})
	key(tea.KeyEnter, 0)
	if m.prompt.Value() != "first\n@notes.txt" || m.stash.open || len(m.stash.items) != 1 {
		t.Fatal(m.View())
	}
	m.prompt.Reset()
	key(tea.KeyTab, 0)
	if m.prompt.Value() != "second" || len(m.stash.items) != 0 {
		t.Fatal(m.View())
	}
	key('s', tea.ModAlt)
	key('s', tea.ModAlt)
	m.Update(agent.Event{Command: "pwd", Approval: make(chan bool, 1)})
	if m.stash.open || strings.Contains(m.View().Content, "Stash") {
		t.Fatal("approval must take priority")
	}
	m.turn = nil
	m.Update(tea.PasteMsg{Content: "/stash"})
	key(tea.KeyEnter, 0)
	if !m.stash.open {
		t.Fatal(m.View())
	}
	key('d', tea.ModCtrl)
	if len(m.stash.items) != 0 || m.stash.open {
		t.Fatal(m.View())
	}
	m.masked = true
	m.Update(tea.PasteMsg{Content: "private"})
	key('s', tea.ModAlt)
	if len(m.stash.items) != 0 {
		t.Fatal("saved masked key")
	}
}

func TestStashFullKeepsDraft(t *testing.T) {
	m := queueApp(t)
	for i := 0; i < stashLimit; i++ {
		if err := m.stash.save("old"); err != nil {
			t.Fatal(err)
		}
	}
	m.prompt.SetValue("keep this")
	m.stashKey("alt+s")
	if !m.stash.open || m.prompt.Value() != "keep this" {
		t.Fatal(m.View())
	}
	m.stashKey("ctrl+d")
	m.stashKey("esc")
	m.stashKey("alt+s")
	m.stashKey("tab")
	if m.prompt.Value() != "keep this" || len(m.stash.items) != stashLimit-1 {
		t.Fatal(m.View())
	}
}
