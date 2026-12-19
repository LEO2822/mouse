package ui

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"mouse/internal/agent"
)

func TestActivity(t *testing.T) {
	start := time.Now()
	a := active{start: start, inputBytes: 14}
	check := func(seconds int, expected string) {
		t.Helper()
		now := start.Add(time.Duration(seconds) * time.Second)
		got := sgr.ReplaceAllString(a.status(80, now), "")
		if got != "• "+expected {
			t.Fatalf("got %q, want %q", got, expected)
		}
		blink := sgr.ReplaceAllString(a.status(80, now.Add(500*time.Millisecond)), "")
		if strings.TrimLeft(blink, "• ") != expected || (a.approval == nil && blink == got) {
			t.Fatal(blink)
		}
		for w := 18; w <= 80; w++ {
			if lipgloss.Width(a.status(w, now)) >= w {
				t.Fatalf("overflow at %d", w)
			}
		}
	}
	check(0, "Thinking (0s) (↑~4 ↓0)")
	a.receive(agent.Event{Delta: "hello"}, 80, 24)
	check(1, "Generating (1s) (↑~4 ↓~2)")
	a.receive(agent.Event{Usage: agent.Usage{In: 30, Out: 12}}, 80, 24)
	a.receive(agent.Event{Command: "pwd", Approval: make(chan bool)}, 80, 24)
	check(2, "Asking (2s) (↑30 ↓12)")
	a.approval = nil
	a.receive(agent.Event{Command: "pwd"}, 80, 24)
	check(3, "Running (3s) (↑30 ↓12) · pwd")
	a.receive(agent.Event{Command: "pwd", Result: "exit 0\n/", Ran: true}, 80, 24)
	check(4, "Thinking (4s) (↑~32 ↓12)")
	a.receive(agent.Event{RetryAt: start.Add(7 * time.Second)}, 80, 24)
	check(5, "Retrying in 2s (5s) (↑~32 ↓12)")
	check(7, "Thinking (7s) (↑~32 ↓12)")
	a.receive(agent.Event{Delta: "OK"}, 80, 24)
	check(65, "Generating (1m05s) (↑~32 ↓~13)")
}

func TestParallelActivity(t *testing.T) {
	a := active{start: time.Now()}
	a.receive(agent.Event{Command: "pwd", Remaining: 1}, 80, 24)
	a.receive(agent.Event{Command: "ls", Remaining: 2}, 80, 24)
	if !strings.Contains(a.display(80, 24), "2 parallel calls") {
		t.Fatal(a.display(80, 24))
	}
	a.receive(agent.Event{Command: "pwd", Result: "exit 0", Ran: true, Remaining: 1}, 80, 24)
	if !strings.Contains(a.display(80, 24), "Running") {
		t.Fatal("still waiting for ls")
	}
	a.receive(agent.Event{Command: "ls", Result: "exit 0", Ran: true}, 80, 24)
	if view := a.display(80, 24); !strings.Contains(view, "Thinking") || !strings.Contains(view, "2 calls") {
		t.Fatal(view)
	}
}

func TestCompacting(t *testing.T) {
	m, err := New(t.TempDir(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	m.popup = menu{}
	action := option{id: "/compact"}
	if cmd := m.choose(commands, action); cmd != nil || m.turn != nil {
		t.Fatal("contacted model with no history")
	}
	if err = m.history.Append(agent.Turn{Messages: []agent.Message{{Role: "user", Text: "previous"}}}); err != nil {
		t.Fatal(err)
	}
	if cmd := m.choose(commands, action); cmd == nil {
		t.Fatal("missing command")
	}
	a := m.turn
	a.receive(agent.Event{Delta: "summary text"}, 80, 24)
	s := sgr.ReplaceAllString(a.display(80, 24), "")
	if !strings.Contains(s, "Compacting") || strings.Contains(s, "summary text") || !strings.Contains(s, "↑~2 ↓~3") {
		t.Fatal(s)
	}
	a.stopping = true
	a.finish(finished{turn: agent.Turn{Compacted: true}}, &m.history, 80)
	if len(m.history.Messages()) != 1 || m.history.Messages()[0].Text != "previous" {
		t.Fatal("cancellation changed history")
	}
}

func TestApprovalLayout(t *testing.T) {
	a := active{start: time.Now(), approval: make(chan bool, 1)}
	for _, command := range []string{"pwd", strings.Repeat("long command ", 100)} {
		a.command = command
		for w := 20; w <= 80; w++ {
			screen := a.display(w, 20)
			if lipgloss.Width(screen) >= w || !strings.Contains(screen, "Asking") || a.allow(w, 20) != strings.Contains(screen, "ctrl+y") {
				t.Fatalf("at %d: %q", w, screen)
			}
		}
	}
}

func TestContextIndicator(t *testing.T) {
	root := t.TempDir()
	m, err := New(root, "project")
	if err != nil {
		t.Fatal(err)
	}
	m.selectedProvider = "test"
	m.catalog = map[string]agent.Model{"example": {Context: 1000}}
	m.selectModel(option{id: "example"}, "")
	m, err = New(root, "project")
	if err != nil || m.Window != 1000 {
		t.Fatal("lost context limit")
	}
	if err = m.history.Append(agent.Turn{ContextTokens: 300, Messages: []agent.Message{{Role: "user", Text: "hello"}}}); err != nil {
		t.Fatal(err)
	}
	check := func(label string) {
		t.Helper()
		if view := m.View().Content; !strings.Contains(view, label) {
			t.Fatal(view, label)
		}
	}
	check("~30% context")
	m.turn, _ = submission{text: strings.Repeat("a", 400)}.start(m.account, 80)
	defer m.turn.cancel()
	check("~40% context")
	m.turn.receive(agent.Event{ContextTokens: 800}, 80, 24)
	check("~80% context")
	m.turn = nil
	m.Window = 0
	check("~300 tokens")
	m.choose(commands, option{id: "/new"})
	check("~0 tokens")
	m.choose(commands, option{id: "/resume"})
	check("~300 tokens")
}
