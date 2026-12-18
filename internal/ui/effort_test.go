package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
	"mouse/internal/auth"
)

func TestSelectEffort(t *testing.T) {
	root := t.TempDir()
	m, err := New(root, "project")
	if err != nil {
		t.Fatal(err)
	}
	press := func(key rune) { m.Update(tea.KeyPressMsg{Code: key}) }
	enter := func(s string) { m.Update(tea.PasteMsg{Content: s}); press(tea.KeyEnter) }
	m.selectedProvider = auth.Router
	m.busy = func() {}
	models := catalog{name: auth.Router, list: []agent.Model{{ID: "one", Label: "First", Efforts: []string{"low", "high"}}, {ID: "two", Label: "Second"}}}
	m.Update(models)
	press(tea.KeyEnter)
	enter("/effort")
	if m.popup.title != efforts || len(m.popup.items) != 3 {
		t.Fatal(m.popup)
	}
	press(tea.KeyDown)
	press(tea.KeyEnter)
	if m.provider().Effort != "low" || !strings.Contains(m.View().Content, "one · low") {
		t.Fatal(m.View())
	}
	restored, err := New(root, "project")
	if err != nil || restored.provider().Effort != "low" {
		t.Fatal("lost effort on restart", err)
	}
	cmd := restored.choose(commands, option{id: "/effort"})
	if cmd == nil {
		t.Fatal("missing catalog refresh")
	}
	restored.Update(models)
	if restored.popup.pos != 1 || restored.popup.title != efforts {
		t.Fatal(restored.popup)
	}
	restored.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	restored.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if restored.provider().Effort != "" {
		t.Fatal("default sent an override")
	}
	m.busy = func() {}
	m.Update(models)
	press(tea.KeyDown)
	press(tea.KeyEnter)
	enter("/effort")
	if m.Effort != "" || m.popup.title != "" || !strings.Contains(m.notice, "no reasoning") {
		t.Fatal("unsupported model", m.config, m.popup, m.notice)
	}
}

func TestEffortFromFilteredModelPicker(t *testing.T) {
	m, err := New(t.TempDir(), "project")
	if err != nil {
		t.Fatal(err)
	}
	m.Provider, m.Model = auth.Chat, "old"
	m.selectedProvider = auth.Router
	m.busy = func() {}
	m.Update(catalog{name: auth.Router, list: []agent.Model{{ID: "first", Label: "First"}, {ID: "two", Label: "Second", Efforts: []string{"low", "high"}}}})
	press := func(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }
	m.Update(tea.PasteMsg{Content: "sec"})
	press(tea.KeyRight)
	if m.popup.title != efforts || m.Model != "old" || m.Provider != auth.Chat {
		t.Fatal(m.popup, m.config)
	}
	press(tea.KeyDown)
	press(tea.KeyEsc)
	if m.prompt.Value() != "sec" || m.popup.title != models || m.Model != "old" || m.Effort != "" {
		t.Fatal(m.popup, m.config)
	}
	press(tea.KeyRight)
	press(tea.KeyUp)
	press(tea.KeyEnter)
	if m.Model != "two" || m.Provider != auth.Router || m.Effort != "high" {
		t.Fatal(m.config)
	}
}

func TestEffortMenuShowsNewLevels(t *testing.T) {
	m := effortMenu([]string{"high", "ultra", "persistent"}, "persistent")
	if len(m.items) != 4 || m.items[2].label != "Ultra" || m.items[3].label != "Persistent" || m.pos != 3 {
		t.Fatal(m.items, m.pos)
	}
}
