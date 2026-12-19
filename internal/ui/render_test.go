package ui

import (
	"strings"
	"testing"
)

func TestStreaming(t *testing.T) {
	var tr transcript
	out := tr.feed("first\nsec", false, 80)
	if len(out) != 1 || out[0] != "first" || strings.Join(tr.preview(80), "\n") != "sec" {
		t.Fatal(out)
	}
	out = tr.feed("ond\n| A | B |\n| --- | --- |\n| hi | ok |", true, 80)
	if out[0] != "second" || !strings.Contains(strings.Join(out, ""), "└") || strings.Join(tr.preview(80), "\n") != "" {
		t.Fatal(out)
	}
	if clean("a\x1b\x07\r\u202eb") != "ab" {
		t.Fatal("unsafe output")
	}
}

func TestLongLine(t *testing.T) {
	var tr transcript
	line := strings.Repeat("日本語", 3000)
	rows := tr.feed(line, false, 42)
	if len(tr.partial) > maxPartialBytes {
		t.Fatal("unbounded partial line")
	}
	rows = append(rows, tr.feed("", true, 42)...)
	if strings.Join(rows, "") != line {
		t.Fatal("lost text")
	}
}

func TestAlignTranscript(t *testing.T) {
	for _, s := range replyLines([]string{"here is some long text for a small screen"}, 14) {
		if !strings.HasPrefix(s, "  ") || len(s) > 13 {
			t.Fatalf("%q", s)
		}
	}
	if strings.Count(question("one\ntwo", 40), "│") != 2 {
		t.Fatal("second prompt line not marked")
	}
}

func TestLongStyledParagraph(t *testing.T) {
	var tr transcript
	body := strings.Repeat("formatted words ", 60)
	for _, part := range []string{"**", body, "**"} {
		if out := tr.feed(part, false, 24); len(out) > 0 {
			t.Fatal("split an unfinished span at the terminal width")
		}
	}
	want := bold.Render(body)
	if got := strings.Join(tr.preview(24), ""); got != want {
		t.Fatal("preview lost style")
	}
	if got := strings.Join(tr.feed("", true, 90), ""); got != want {
		t.Fatal("resize lost style")
	}
}

func TestFenceSpacing(t *testing.T) {
	var tr transcript
	rows := tr.feed("Before\n\n```\nfoo **bar**\n```\n\nAfter", true, 50)
	if got := strings.Join(rows, "\n"); got != "Before\n\n  foo **bar**\n\nAfter" {
		t.Fatal(got)
	}
}

func TestFencesAcrossFrames(t *testing.T) {
	for _, mark := range []string{"~~~", "````", "   ````"} {
		var tr transcript
		source := mark + "md\n```\n| a | b |\n**literal**\n" + mark + "\n**done**"
		var rows []string
		for _, r := range source {
			rows = append(rows, tr.feed(string(r), false, 60)...)
			_ = tr.preview(60)
		}
		rows = append(rows, tr.feed("", true, 60)...)
		got := sgr.ReplaceAllString(strings.Join(rows, "\n"), "")
		if got != "  md\n  ```\n  | a | b |\n  **literal**\ndone" {
			t.Errorf("%q: %q", mark, got)
		}
	}
}
