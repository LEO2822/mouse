package ui

import (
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
	a.receive(agent.Event{Delta: "partial"}, 80)
	v := e.render(a.display(80, 25), "restricted")
	if !strings.Contains(v.Content, "draft") || !strings.Contains(v.Content, "partial") {
		t.Fatal(v.Content)
	}
	a.receive(agent.Event{Command: "printf '\\n'\nwhoami", Approval: make(chan bool)}, 80)
	if !a.allow(80, 25) || a.allow(10, 8) || !strings.Contains(a.display(80, 25), "ctrl+y") {
		t.Fatal("approval")
	}
}
