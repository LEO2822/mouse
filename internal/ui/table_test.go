package ui

import (
	"charm.land/lipgloss/v2"
	"strings"
	"testing"
)

func TestTablePreview(t *testing.T) {
	var tr transcript
	for _, r := range "| Name | Job |\n| --- | --- |\n| **Mouse** | Terminal assistant |" {
		tr.feed(string(r), false, 27)
		live := strings.Join(tr.preview(27), "\n")
		if strings.ContainsAny(live, "|*") || strings.Contains(live, "---") {
			t.Fatalf("unformatted: %q", live)
		}
	}
	final := tr.feed("", true, 27)
	for _, s := range final {
		if lipgloss.Width(s) > 27 {
			t.Fatalf("overflow %q", s)
		}
	}
	if !strings.Contains(strings.Join(final, ""), "Mouse") {
		t.Fatal(final)
	}
}
func TestCodeWithPipes(t *testing.T) {
	var tr transcript
	tr.feed("```text\n| foo | bar |", false, 60)
	if !strings.Contains(strings.Join(tr.preview(60), "\n"), "| foo | bar |") {
		t.Fatal(strings.Join(tr.preview(60), "\n"))
	}
}

func TestTableUpdatesByRow(t *testing.T) {
	var tr transcript
	tr.feed("| Name | Job |\n| --- | --- |\n| One | A |\n", false, 50)
	base := strings.Join(tr.preview(50), "\n")
	if !strings.Contains(base, "One") {
		t.Fatal(base)
	}
	for _, r := range "| Two | A much longer description " {
		tr.feed(string(r), false, 50)
		if live := strings.Join(tr.preview(50), "\n"); live != base {
			t.Fatalf("table moved before row closed: %s", live)
		}
	}
	tr.feed("|", false, 50)
	live := strings.Join(tr.preview(50), "\n")
	if !strings.Contains(live, "Two") || live != strings.Join(tr.feed("", true, 50), "\n") {
		t.Fatal(live)
	}
}

func TestTablePipeAndCompactLayout(t *testing.T) {
	var tr transcript
	tr.feed("| Input | Meaning |\n|---|---|\n| `a || b` | a \\| b |", false, 50)
	if tr.holdRow() {
		t.Fatal("closed row hidden")
	}
	wide := strings.Join(tr.preview(50), "\n")
	if !strings.Contains(wide, "a || b") || !strings.Contains(wide, "a | b") || !strings.Contains(wide, "┬") {
		t.Fatal(wide)
	}
	narrow := strings.Join(tr.feed("", true, 10), "\n")
	if !strings.Contains(narrow, "a || b") || strings.Contains(narrow, "---") || strings.Contains(narrow, "`") {
		t.Fatal(narrow)
	}
}
