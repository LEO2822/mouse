package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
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
