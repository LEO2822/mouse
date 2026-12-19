package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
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
	var text strings.Builder
	for {
		msg := a.wait().(agent.Event)
		if msg.Command != "" {
			if msg.Command != "pwd" {
				t.Fatal(msg.Command)
			}
			break
		}
		text.WriteString(msg.Delta)
		a.receive(msg, 80, 24)
		if frame := a.display(80, 24); strings.Contains(frame, "**") {
			t.Fatal(frame)
		}
	}
	if text.String() != "- **Write** code\nnext" {
		t.Fatal(text.String())
	}
	frame := a.display(80, 24)
	if !strings.Contains(frame, "Write") || strings.Contains(frame, "**") || !strings.Contains(frame, "next") {
		t.Fatal(frame)
	}
	if _, ok := a.wait().(finished); !ok {
		t.Fatal("lost completion")
	}
}

func TestRevealBoundaries(t *testing.T) {
	for _, tc := range []struct {
		tr          transcript
		first, rest string
	}{
		{transcript{}, "Hello  ", "world"},
		{transcript{}, "## First ", "heading"},
		{transcript{}, "- **Write ", "code**"},
		{transcript{}, "⏱️ ", "日本語 text"},
		{transcript{}, "```go\nfunc main() {}\n```\n", "Done."},
		{transcript{partial: "``"}, "`go\nx := 1\n```\n", "Next"},
		{transcript{fence: "```"}, "a b\nc d\n```\n", "After"},
		{transcript{}, "~~~go\nx := 1\n~~~\n", "After"},
		{transcript{}, "````md\n```go\nx := 1\n```\n````\n", "After"},
		{transcript{partial: "| A"}, " | B |\n| - | - |\n| one | two |\n", "After"},
	} {
		s := tc.first + tc.rest
		if got := s[:tc.tr.frameEnd(s, 1)]; got != tc.first {
			t.Errorf("got %q, want %q", got, tc.first)
		}
	}
}

func TestCancelDuringReveal(t *testing.T) {
	done := make(chan struct{})
	a := active{events: make(chan tea.Msg, 2)}
	a.done = done
	a.pending = "hidden text"
	a.events <- agent.Event{Command: "pwd"}
	a.events <- finished{}
	close(done)
	if _, ok := a.wait().(finished); !ok || a.pending != "" {
		t.Fatal("played queued text after cancellation")
	}
	a.pending, a.next = "more", finished{}
	if _, ok := a.wait().(finished); !ok {
		t.Fatal("lost buffered completion")
	}
}

func TestBurstPlayback(t *testing.T) {
	const reply = "One two three four five six seven eight nine ten."
	a := active{events: make(chan tea.Msg, 2)}
	a.events <- agent.Event{Delta: reply}
	a.events <- finished{}
	var got strings.Builder
	frames := 0
	for {
		msg, ok := a.wait().(agent.Event)
		if !ok {
			break
		}
		frames++
		got.WriteString(msg.Delta)
		a.receive(msg, 80, 24)
	}
	if got.String() != reply || frames < 2 || frames > 13 {
		t.Fatalf("%d frames: %q", frames, got.String())
	}
}

func TestStopKeepsFormattedPreview(t *testing.T) {
	a := active{cancel: func() {}, start: time.Now()}
	a.receive(agent.Event{Delta: "Try **these commands"}, 80, 24)
	a.stopping = true
	got := fmt.Sprint(a.finish(finished{}, nil, 80)())
	if strings.Contains(got, "**") || !strings.Contains(got, "these commands") || !strings.Contains(got, "Stopped") {
		t.Fatal(got)
	}
}
