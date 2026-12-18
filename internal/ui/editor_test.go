package ui

import (
	tea "charm.land/bubbletea/v2"
	"strings"
	"testing"
)

func TestComposer(t *testing.T) {
	e := newEditor()
	e.resize(60)
	e.edit(tea.PasteMsg{Content: "next\nquestion"})
	for _, s := range []string{"one\n", "two\nthree\n", ""} {
		v := e.render(s, "status")
		if !strings.Contains(v.Content, "question") || v.Cursor == nil || v.Cursor.Y != strings.Count(s, "\n")+1 {
			t.Fatal(v.Content, v.Cursor)
		}
	}
	e.masked = true
	e.edit(tea.PasteMsg{Content: "sensitive"})
	if strings.Contains(e.render("", "").Content, "sensitive") {
		t.Fatal("key shown")
	}
}
