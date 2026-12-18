package ui

import (
	"strings"
	"testing"
)

func TestStreaming(t *testing.T) {
	var tr transcript
	out := tr.feed("first\nsec", false, 80)
	if len(out) != 1 || out[0] != "first" || tr.live(80) != "sec\n" {
		t.Fatal(out)
	}
	out = tr.feed("ond\n| A | B |\n| --- | --- |\n| hi | ok |", true, 80)
	if out[0] != "second" || !strings.Contains(strings.Join(out, ""), "└") || tr.live(80) != "" {
		t.Fatal(out)
	}
	if clean("a\x1b\x07\r\u202eb") != "ab" {
		t.Fatal("unsafe output")
	}
}
