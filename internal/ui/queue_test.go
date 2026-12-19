package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

func queueApp(t *testing.T) *App {
	t.Helper()
	m, err := New(t.TempDir(), "project")
	if err != nil {
		t.Fatal(err)
	}
	m.popup = menu{}
	m.Provider = "test"
	m.turn = &active{inbox: make(chan agent.FollowUp, 1), start: time.Now(), cancel: func() {}}
	return m
}

func TestQueueOrder(t *testing.T) {
	m := queueApp(t)
	enqueue := func(text string) {
		m.Update(tea.PasteMsg{Content: text})
		m.Update(tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	}
	enqueue("one")
	enqueue("second")
	if !strings.Contains(m.View().Content, "2 queued") {
		t.Fatal(m.View())
	}
	m.Update(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
	if m.prompt.Value() != "second" || len(m.queue) != 1 {
		t.Fatal(m.queue)
	}
	enqueue(" edited")
	m.prompt.SetValue("new draft")
	for _, want := range []string{"one", "second edited"} {
		m.Update(finished{turn: agent.Turn{Messages: []agent.Message{{Role: "assistant", Text: "reply"}}}})
		if m.turn == nil || m.prompts.items[len(m.prompts.items)-1] != want || m.prompt.Value() != "new draft" {
			t.Fatal(m.queue, m.prompt.Value())
		}
	}
	m.Update(finished{})
	if m.turn != nil || m.prompt.Value() != "new draft" {
		t.Fatal("draft submitted")
	}
}

func TestQueueFailureAndApproval(t *testing.T) {
	m := queueApp(t)
	m.prompt.SetValue("/new")
	m.followUp(false)
	if len(m.queue) != 0 || m.prompt.Value() != "/new" {
		t.Fatal("queued command")
	}
	ch := make(chan bool, 1)
	m.turn.approval = ch
	m.prompt.SetValue("first")
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if <-ch || len(m.queue) != 0 {
		t.Fatal("approval conflicted with queue")
	}
	m.followUp(false)
	m.prompt.SetValue("second")
	m.followUp(false)
	m.Update(finished{err: errors.New("failure")})
	if m.turn != nil || m.prompt.Value() != "first" || len(m.queue) > 0 || m.prompts.items[0] != "second" {
		t.Fatal("did not recover queue")
	}
}
