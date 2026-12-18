package ui

import (
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

const (
	frameTime = 24 * time.Millisecond
	catchUp   = 300 * time.Millisecond
)

type reveal struct {
	done     <-chan struct{}
	next     tea.Msg
	pending  string
	deadline time.Time
}

// One wait runs at a time, after the previous frame has reached the transcript.
// Collect new text during playback, without reading past a tool or completion.
func (t *active) wait() tea.Msg {
	if t.pending == "" {
		if t.next != nil {
			msg := t.next
			t.next = nil
			return msg
		}
		msg := <-t.events
		e, ok := msg.(agent.Event)
		if !ok || e.Delta == "" {
			return msg
		}
		t.pending = e.Delta
		t.deadline = time.Now().Add(catchUp)
	}

	timer := time.NewTimer(frameTime)
	defer timer.Stop()
	var more strings.Builder
	events := t.events
	for {
		if t.next != nil || len(t.pending)+more.Len() >= 64<<10 {
			events = nil
		}
		select {
		case <-t.done:
			t.pending = ""
			if f, ok := t.next.(finished); ok {
				return f
			}
			for {
				msg := <-t.events
				if f, ok := msg.(finished); ok {
					return f
				}
			}
		case msg := <-events:
			e, ok := msg.(agent.Event)
			if !ok || e.Delta == "" {
				t.next = msg
			} else {
				more.WriteString(e.Delta)
			}
		case <-timer.C:
			text := t.pending + more.String()
			t.pending = ""
			frames := int(time.Until(t.deadline)/frameTime) + 1
			if frames > 1 && !t.compacting {
				cut := t.text.frameEnd(text, (len(text)-1)/frames+1)
				text, t.pending = text[:cut], text[cut:]
			}
			return agent.Event{Delta: text}
		}
	}
}

// Split source text before styling, so a frame never cuts a terminal escape.
// Keep available code blocks and tables together, even across provider chunks.
func (t transcript) frameEnd(text string, target int) int {
	code := t.code
	for pos := 0; pos < len(text); {
		line, _, newline := strings.Cut(text[pos:], "\n")
		end := pos + len(line)
		if newline {
			end++
		}
		prefix := line
		if pos == 0 && t.partial != "" {
			prefix = t.partial[:min(3, len(t.partial))] + line[:min(3, len(line))]
		}
		fence := strings.HasPrefix(prefix, "```")
		if fence || code {
			if fence {
				code = !code
			}
			pos = end
			if !code && pos >= target {
				return pos
			}
			continue
		}
		if strings.HasPrefix(prefix, "|") {
			pos = end
			if pos >= target && !strings.HasPrefix(text[pos:], "|") {
				return pos
			}
			continue
		}
		if end >= target {
			start := strings.TrimLeftFunc(line, unicode.IsSpace)
			if pos == 0 && t.partial != "" {
				start = line
			} else if mark, rest, ok := strings.Cut(start, " "); ok &&
				(mark == "-" || mark == "+" || mark == "*" || mark == ">" || strings.Trim(mark, "#") == "") {
				start = rest
			}
			inSpace := false
			for i, r := range start {
				space := unicode.IsSpace(r)
				at := pos + len(line) - len(start) + i
				if inSpace && !space && at >= target {
					return at
				}
				inSpace = space
			}
			if strings.TrimSpace(line) != "" {
				return end
			}
		}
		pos = end
	}
	return len(text)
}
