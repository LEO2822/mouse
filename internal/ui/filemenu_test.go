package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestFileMenu(t *testing.T) {
	m := queueApp(t)
	key := func(code rune) { m.Update(tea.KeyPressMsg{Code: code}) }
	add := func(text string) { m.Update(tea.PasteMsg{Content: text}) }
	add("Read @")
	index := fileList{m.files, []string{"main.go", "my notes.txt"}}
	add("m")
	m.Update(index)
	if !strings.Contains(m.View().Content, "Attach file") {
		t.Fatal(m.View())
	}
	key(tea.KeyDown)
	key(tea.KeyTab)
	if m.prompt.Value() != `Read @"my notes.txt" ` || !strings.Contains(m.View().Content, "Attach · my notes.txt") {
		t.Fatal(m.View())
	}
	add("@ma")
	m.Update(index)
	if len(m.files.rows) != 0 {
		t.Fatal("accepted stale list")
	}
	m.Update(fileList{m.files, index.paths})
	key(tea.KeyEsc)
	if !strings.HasSuffix(m.prompt.Value(), "@ma") || m.files != nil || m.turn.stopping {
		t.Fatal(m.View())
	}
	add("in.go")
	m.Update(fileList{m.files, index.paths})
	if len(m.files.rows) != 0 {
		t.Fatal("exact path needs no completion")
	}
	m.prompt.SetValue("漢字  here\nnext")
	m.prompt.CursorUp()
	m.prompt.SetCursorColumn(3)
	add("@m")
	m.Update(fileList{m.files, index.paths})
	key(tea.KeyEnter)
	if m.prompt.Value() != "漢字 @main.go here\nnext" || m.prompt.Line() != 0 || m.prompt.Column() != 11 {
		t.Fatal(m.prompt.Value(), m.prompt.Column())
	}
}
