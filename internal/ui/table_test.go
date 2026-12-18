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
		live := tr.live(27)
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
	if !strings.Contains(tr.live(60), "| foo | bar |") {
		t.Fatal(tr.live(60))
	}
}
