package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"mouse/internal/agent"
	"mouse/internal/auth"
)

func TestStreamResize(t *testing.T) {
	m, err := New(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	m.popup = menu{}
	m.turn = &active{start: time.Now()}
	const answer = "Before you run the tests, save your changes."
	m.Update(agent.Event{Delta: answer + "\nNext"})
	m.Update(tea.PasteMsg{Content: "draft"})
	for _, width := range []int{28, 96, 42, 80} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		view := m.View().Content
		if lipgloss.Width(view) >= width || !strings.Contains(view, "draft") ||
			!strings.Contains(view, "Next") || strings.Contains(view, answer) != (width >= len(answer)+3) {
			t.Fatalf("at %d columns: %q", width, view)
		}
	}
}

func TestNavigation(t *testing.T) {
	m, e := New(t.TempDir(), "workspace")
	if e != nil {
		t.Fatal(e)
	}
	key := func(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }
	typeText := func(s string) { m.Update(tea.PasteMsg{Content: s}) }
	if !strings.Contains(m.View().Content, "Welcome to Mouse") {
		t.Fatal(m.View())
	}
	key(tea.KeyDown)
	if m.popup.pos != 1 {
		t.Fatal("selection did not move")
	}
	m.selectedProvider = auth.Chat
	m.busy = func() {}
	m.Update(catalog{name: auth.Chat, list: []agent.Model{{ID: "one", Label: "First"}, {ID: "two", Label: "Second"}}})
	typeText("sec")
	key(tea.KeyEnter)
	if m.Model != "two" || m.Provider != auth.Chat {
		t.Fatal(m.Model, m.Provider)
	}
	typeText("/mode")
	key(tea.KeyEnter)
	if m.popup.title != modes {
		t.Fatal(m.popup.title)
	}
	key(tea.KeyDown)
	key(tea.KeyEnter)
	if m.Mode != agent.Auto {
		t.Fatal(m.Mode)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.turn = &active{inbox: make(chan agent.FollowUp, 1), start: time.Now(), cancel: cancel}
	m.Update(agent.Event{Delta: "streaming"})
	typeText("my next prompt")
	key(tea.KeyEnter)
	if !strings.Contains(m.View().Content, "my next prompt") {
		t.Fatal("lost draft")
	}
	key(tea.KeyEsc)
	if ctx.Err() != nil || !strings.Contains(m.View().Content, "esc again to interrupt") {
		t.Fatal("first escape must only arm interruption")
	}
	key(tea.KeyEsc)
	if ctx.Err() == nil {
		t.Fatal("did not stop")
	}
	m.Update(finished{err: ctx.Err()})
	if m.prompt.Value() != "my next prompt" {
		t.Fatal("lost draft after interruption")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt})
	typeText("second line")
	if m.prompt.Value() != "my next prompt\nsecond line" {
		t.Fatal(m.prompt.Value())
	}
}

func TestInterruptWindow(t *testing.T) {
	m, err := New(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	m.popup = menu{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.turn = &active{cancel: cancel, start: time.Now()}
	esc := tea.KeyPressMsg{Code: tea.KeyEsc}
	m.Update(esc)
	m.interruptUntil = time.Now().Add(-time.Second)
	m.Update(esc)
	m.Update(tea.PasteMsg{Content: "draft"})
	m.Update(esc)
	if ctx.Err() != nil {
		t.Fatal("unrelated presses interrupted the turn")
	}
	m.turn = nil
	m.Update(esc)
	if m.prompt.Value() != "draft" {
		t.Fatal("lost draft after turn ended")
	}
	m.Update(esc)
	if m.prompt.Value() != "" {
		t.Fatal("idle escape failed")
	}
	m.turn = &active{cancel: cancel, start: time.Now(), approval: make(chan bool, 1)}
	m.Update(tea.KeyPressMsg{Mod: tea.ModCtrl, Code: 'c'})
	if ctx.Err() == nil || !m.turn.stopping {
		t.Fatal("ctrl+c did not cancel")
	}
}

func TestCachedPreview(t *testing.T) {
	m, err := New(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	m.popup = menu{}
	a := &active{start: time.Now()}
	m.turn = a
	m.Update(tea.PasteMsg{Content: "my draft"})
	for _, delta := range []string{"**A", " title**\n", "| X | Y |\n| - | - |\n", "| One | A ", "longer ", "word |", "\n| Two | B |\n", "\nAfter"} {
		m.Update(agent.Event{Delta: delta})
		for _, w := range []int{m.width, 28, 80} {
			if w != m.width {
				m.Update(tea.WindowSizeMsg{Width: w, Height: 36})
			}
			view := m.View().Content
			want := strings.Join(replyLines(a.text.preview(inner(w)), w), "\n")
			if !strings.Contains(view, want) || !strings.Contains(view, "my draft") {
				t.Fatalf("stale preview %q in %q", want, view)
			}
		}
	}
	m.Update(agent.Event{Command: "pwd"})
	if strings.Contains(m.View().Content, "After") {
		t.Fatal("preview repeated at tool boundary")
	}
}
