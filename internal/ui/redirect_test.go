package ui

import (
	"strings"
	"testing"
	"time"

	"mouse/internal/agent"
)

func TestRedirectDisplay(t *testing.T) {
	a := &active{start: time.Now(), steering: &submission{text: "continue", files: "data"}}
	a.receive(agent.Event{Delta: "```go\npartial"}, 80, 24)
	a.receive(agent.Event{Steered: "continue"}, 80, 24)
	if a.steering != nil || a.generating || a.text.partial != "" || len(a.rows)+len(a.tail) > 0 || a.inputBytes != 12 {
		t.Fatal(a)
	}
	a.receive(agent.Event{Command: "sleep 1"}, 80, 24)
	a.receive(agent.Event{Command: "sleep 1", Background: true}, 80, 24)
	if a.command != "" || !strings.Contains(a.display(80, 24), "1 background") {
		t.Fatal(a.display(80, 24))
	}
	a.receive(agent.Event{Delta: "new answer"}, 80, 24)
	a.receive(agent.Event{Waiting: true}, 80, 24)
	if !strings.Contains(a.display(80, 24), "Running") {
		t.Fatal(a.display(80, 24))
	}
	a.receive(agent.Event{Settled: "sleep 1", Result: "exit 0"}, 80, 24)
	if a.background != 0 || a.waiting || len(a.tail) > 0 {
		t.Fatal(a)
	}
}
