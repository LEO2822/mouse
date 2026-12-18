package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestComposer(t *testing.T) {
	e := newEditor()
	e.resize(60)
	e.edit(tea.PasteMsg{Content: "next\nquestion"})
	for _, s := range []string{"one\n", "two\nthree\n", ""} {
		v := e.render(s, "status")
		if !strings.Contains(v.Content, "question\x1b[7;") || v.Cursor != nil {
			t.Fatal(v.Content, v.Cursor)
		}
	}
	e.masked = true
	e.edit(tea.PasteMsg{Content: "sensitive"})
	if v := e.render("", ""); strings.Contains(v.Content, "sensitive") || !strings.Contains(v.Content, "•••\x1b[7;") || v.Cursor != nil {
		t.Fatal("key shown")
	}
}

func TestCaretAfterReflow(t *testing.T) {
	e := newEditor()
	e.resize(80)
	e.edit(tea.PasteMsg{Content: strings.Repeat("hello 世界 ", 16) + "end"})
	for _, w := range []int{20, 32, 94, 28} {
		e.resize(w)
		v := e.render("answer\n\n", "footer")
		before, _, _ := strings.Cut(v.Content, "\x1b[7;")
		if !strings.Contains(before, "end") || strings.Count(v.Content, "\x1b[7;") != 1 {
			t.Fatalf("width %d: %q", w, v.Content)
		}
	}
	e.prompt.Reset()
	v := e.render("\n", "footer")
	if !strings.Contains(v.Content, "│ \x1b[m\x1b[7;") {
		t.Fatal(v.Content)
	}
}
