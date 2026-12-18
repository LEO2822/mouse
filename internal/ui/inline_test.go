package ui

import (
	"strings"
	"testing"
)

func TestLiveFormatting(t *testing.T) {
	for _, s := range []string{"- **Write code** in `Go`", "## Build locally", "> **Note**", "*italic*"} {
		var tr transcript
		for _, r := range s {
			tr.feed(string(r), false, 80)
			if strings.ContainsAny(strings.Join(tr.preview(80), "\n"), "*#`") {
				t.Fatalf("raw syntax while typing %q: %q", s, strings.Join(tr.preview(80), "\n"))
			}
		}
		live := strings.Join(tr.preview(80), "\n")
		completed := tr.feed("", true, 80)
		if len(completed) != 1 || live != completed[0] {
			t.Fatalf("changed after completion: %q %q", live, completed)
		}
	}
}
func TestLiteralCode(t *testing.T) {
	var tr transcript
	tr.feed("```go\n", false, 60)
	tr.feed("x := a ** b", false, 60)
	if !strings.Contains(strings.Join(tr.preview(60), "\n"), "x := a ** b") {
		t.Fatal("interpreted code as markdown")
	}
	if strings.Contains(rich("[file](file:///tmp/x)", false), "\x1b]") {
		t.Fatal("unsafe link")
	}
}
