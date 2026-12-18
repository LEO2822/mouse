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
			if strings.ContainsAny(tr.live(80), "*#`") {
				t.Fatalf("raw syntax while typing %q: %q", s, tr.live(80))
			}
		}
		live := tr.live(80)
		completed := tr.feed("", true, 80)
		if len(completed) != 1 || live != completed[0]+"\n" {
			t.Fatalf("changed after completion: %q %q", live, completed)
		}
	}
}
func TestLiteralCode(t *testing.T) {
	var tr transcript
	tr.feed("```go\n", false, 60)
	tr.feed("x := a ** b", false, 60)
	if !strings.Contains(tr.live(60), "x := a ** b") {
		t.Fatal("interpreted code as markdown")
	}
	if strings.Contains(rich("[file](file:///tmp/x)", false), "\x1b]") {
		t.Fatal("unsafe link")
	}
}
