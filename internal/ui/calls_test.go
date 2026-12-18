package ui

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"mouse/internal/agent"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestGroupedCalls(t *testing.T) {
	a := active{start: time.Now()}
	send := func(e agent.Event) { a.receive(e, 80, 24) }
	check := func(want string) {
		t.Helper()
		view := sgr.ReplaceAllString(a.display(80, 24), "")
		row, _, _ := strings.Cut(view, "\n")
		if row != want || strings.Count(view, "●") != 1 {
			t.Fatal(view)
		}
		t.Log(row)
	}
	for i, cmd := range []string{"pwd", "sw_vers -productVersion", "uname -m"} {
		send(agent.Event{Command: cmd})
		if i == 1 {
			view := a.display(80, 24)
			if strings.Count(view, "Running") != 1 || !strings.Contains(view, "sw_vers -productVersion") || strings.Contains(view, "Ran ") {
				t.Fatal(view)
			}
		}
		send(agent.Event{Command: cmd, Result: "exit 0\noutput", Ran: true})
		if i == 0 {
			check("● Ran pwd ✓")
		}
		send(agent.Event{Usage: agent.Usage{In: 5}})
		send(agent.Event{Delta: "\n  "})
	}
	check("● Ran pwd, sw_vers, uname · 3 calls ✓")
	send(agent.Event{Delta: "Done"})
	if len(a.calls) != 0 || !strings.Contains(a.display(80, 24), "Done") {
		t.Fatal("the reply must close the group")
	}
	send(agent.Event{Command: "date", Result: "exit 0\n", Ran: true})
	check("● Ran date ✓")
}

func TestMixedCallResults(t *testing.T) {
	a := active{}
	a.calls = append(a.calls, result(agent.Event{Command: "go version", Result: "exit status 127 (read-only sandbox, no network)\n", Ran: true}))
	if !strings.Contains(a.callRow(80), "command not found") {
		t.Fatal(a.callRow(80))
	}
	a.calls = []call{{command: "pwd"}, {command: "git status --short --branch | head -n 1"}, result(agent.Event{Command: "git --version", Result: "exit status 1\n", Ran: true})}
	mixed := sgr.ReplaceAllString(a.callRow(80), "")
	if mixed != "● pwd, git, git (exit 1) · 3 calls · 1 failed" {
		t.Fatal(mixed)
	}
	t.Log(mixed)
	a.calls = append(a.calls, result(agent.Event{Command: "touch file", Result: "Denied by user."}))
	for w := 24; w <= 132; w++ {
		s := a.callRow(w)
		if strings.ContainsAny(s, "✓\n") || !strings.Contains(s, "1 failed") || !strings.Contains(s, "1 denied") || lipgloss.Width(s) >= w {
			t.Fatalf("%d: %q", w, s)
		}
	}
	a.command, a.stopping = "interrupted", true
	lines := a.flushCalls(nil, 80)
	if len(lines) != 2 || strings.Contains(lines[0], "interrupted") || !strings.Contains(lines[0], "4 calls") || len(a.flushCalls(nil, 80)) != 0 {
		t.Fatal(lines)
	}
}
