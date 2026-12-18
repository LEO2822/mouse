package ui

import (
	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
	"strings"
	"testing"
	"time"
)

func TestDraftWhileStreaming(t *testing.T) {
	e := newEditor()
	e.resize(80)
	e.prompt.SetValue("draft")
	a := active{start: time.Now()}
	a.receive(agent.Event{Delta: "partial"}, 80, 25)
	v := e.render(a.display(80, 25), "restricted")
	if !strings.Contains(v.Content, "draft") || !strings.Contains(v.Content, "partial") {
		t.Fatal(v.Content)
	}
	a.receive(agent.Event{Command: "printf '\\n'\nwhoami", Approval: make(chan bool)}, 80, 25)
	if !a.allow(80, 25) || a.allow(10, 8) || !strings.Contains(a.display(80, 25), "ctrl+y") {
		t.Fatal("approval")
	}
}

func TestFrameOrdering(t *testing.T) {
	a := active{start: time.Now(), events: make(chan tea.Msg, 8)}
	for _, s := range []string{"- **Wr", "ite**", " code\n", "next"} {
		a.events <- agent.Event{Delta: s}
	}
	a.events <- agent.Event{Command: "pwd"}
	a.events <- finished{}
	msg := a.wait().(agent.Event)
	a.receive(msg, 80, 24)
	frame := a.display(80, 24)
	if !strings.Contains(frame, "Write") || strings.Contains(frame, "**") || !strings.Contains(frame, "next") {
		t.Fatal(frame)
	}
	if a.wait().(agent.Event).Command != "pwd" {
		t.Fatal("lost tool request")
	}
	if _, ok := a.wait().(finished); !ok {
		t.Fatal("lost completion")
	}
}
