package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
	"mouse/internal/auth"
)

func TestPromptArrows(t *testing.T) {
	m, err := New(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	m.popup = menu{}
	m.Provider = auth.Router
	press := func(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }
	write := func(text string) { m.Update(tea.PasteMsg{Content: text}) }
	check := func(text string, col int) {
		t.Helper()
		if m.prompt.Value() != text || m.prompt.Column() != col {
			t.Fatalf("got %q at %d, want %q at %d", m.prompt.Value(), m.prompt.Column(), text, col)
		}
	}
	for _, s := range []string{"hello", "tool", "tool"} {
		write(s)
		press(tea.KeyEnter)
		m.turn.cancel()
		m.turn = nil
	}
	write("draft")
	press(tea.KeyUp)
	check("draft", 0)
	press(tea.KeyUp)
	check("tool", 4)
	write("!")
	press(tea.KeyUp)
	check("tool!", 0)
	press(tea.KeyUp)
	check("hello", 5)
	press(tea.KeyUp)
	press(tea.KeyUp)
	check("hello", 0)
	press(tea.KeyDown)
	check("hello", 5)
	press(tea.KeyDown)
	check("tool!", 5)
	press(tea.KeyDown)
	check("draft", 5)
	press(tea.KeyDown)
	check("draft", 5)
	press(tea.KeyEsc)
	press(tea.KeyUp)
	check("tool", 4)
	press(tea.KeyDown)
	check("", 0)
}

func TestPromptLines(t *testing.T) {
	e := newEditor()
	e.resize(20)
	e.prompts.add("older")
	for _, text := range []string{"one\ntwo\nthree", "hello 世界 this prompt is long enough to wrap twice"} {
		e.prompt.SetValue(text)
		if e.browse(true) {
			t.Fatal("up skipped a line")
		}
		e.edit(tea.KeyPressMsg{Code: tea.KeyUp})
		if e.browse(false) {
			t.Fatal("down skipped a line")
		}
		e.prompt.MoveToBegin()
		if !e.browse(true) || e.prompt.Value() != "older" {
			t.Fatal("missing previous prompt")
		}
		if !e.browse(false) || e.prompt.Value() != text {
			t.Fatal("lost draft")
		}
	}
}

func TestRecallScope(t *testing.T) {
	m, err := New(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	m.selectedProvider = auth.Router
	m.choose(models, option{id: "test"})
	m.prompts.add("first")
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.popup.pos != 1 || m.prompt.Value() != "" {
		t.Fatal("menu navigation intercepted")
	}
	m.popup = menu{}
	m.masked = true
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.prompt.Value() != "" || m.secret.Value() != "" {
		t.Fatal("history in secret field")
	}
	m.masked = false
	if err = m.history.Append(agent.Turn{Messages: []agent.Message{{Role: "user", Text: "saved"}, {Role: "tool", Text: "private result"}, {Role: "assistant", Text: "reply"}}}); err != nil {
		t.Fatal(err)
	}
	m.choose(commands, option{id: "/new"})
	if len(m.prompts.items) != 0 {
		t.Fatal("old session leaked")
	}
	m.choose(commands, option{id: "/resume"})
	if strings.Join(m.prompts.items, ",") != "saved" {
		t.Fatal(m.prompts.items)
	}
	m.turn = &active{}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	if m.prompt.Value() != "saved" {
		t.Fatal("cannot recall while streaming")
	}
}
