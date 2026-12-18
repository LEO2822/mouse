package ui

import (
	"regexp"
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

func TestUnfinishedMarkdown(t *testing.T) {
	for input, want := range map[string]string{
		"`": "", "``": "", "```go": "", "|": "", "1. ": "", "--": "", "***": "",
		"**almost*": "almost", "***bold italic**": "bold italic", "~~old~": "old",
		"see [the guide]": "see the guide", "see [the guide](https://example.org/ab": "see the guide",
		"![diagram": "diagram", "snake_case_name": "snake_case_name",
	} {
		tr := transcript{partial: input}
		got := sgr.ReplaceAllString(strings.Join(tr.preview(40), "\n"), "")
		if got != want {
			t.Errorf("%q previewed as %q, want %q", input, got, want)
		}
	}
}

func TestProgressiveStyles(t *testing.T) {
	linkEscape := regexp.MustCompile("\x1b\\]8;;[^\a]*\a")
	for _, input := range []string{"~~old text~~", "***important***", "[see details](https://example.org/a_(b))", "---"} {
		var tr transcript
		for _, r := range input {
			tr.feed(string(r), false, 40)
			got := sgr.ReplaceAllString(strings.Join(tr.preview(40), ""), "")
			got = linkEscape.ReplaceAllString(got, "")
			if strings.ContainsAny(got, "[]*~") || strings.Contains(got, "---") {
				t.Fatalf("flashed markup in %q: %q", input, got)
			}
		}
		live := strings.Join(tr.preview(40), "")
		if live == "" || live != strings.Join(tr.feed("", true, 40), "") {
			t.Fatalf("changed after completion: %q", live)
		}
	}
}

func TestNestedInlineAndTasks(t *testing.T) {
	for source, want := range map[string]string{
		"- [x] **Run `go test` now**": "☑ Run go test now",
		"- [ ] *Read docs*":           "☐ Read docs",
		"**Use `go test":              "Use go test",
		"`**literal**`":               "**literal**",
	} {
		if got := sgr.ReplaceAllString(paragraph(source, true), ""); got != want {
			t.Errorf("%q: got %q", source, got)
		}
	}
}
