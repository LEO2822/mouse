package ui

import (
	"strings"
	"testing"
)

func TestHighlightDuringStreaming(t *testing.T) {
	for lang, code := range map[string]string{
		"Go":         "func main() { print(123) } // foo",
		"typescript": "const id = \"http://localhost\"",
		"rs":         "let x = true;",
		"python":     "print('# hello') # test",
		"bash":       "echo \"$HOME\"",
		"json":       "{\"key\": false}",
		"diff":       "+ hello",
	} {
		var tr transcript
		tr.feed("```"+lang+"\n", false, 70)
		for _, r := range code {
			tr.feed(string(r), false, 70)
			got := strings.Join(tr.preview(70), "")
			if sgr.ReplaceAllString(got, "") != "  "+tr.partial {
				t.Errorf("%s token lost: %q", lang, got)
			}
		}
		live := strings.Join(tr.preview(70), "")
		final := strings.Join(tr.feed("\n```", true, 70), "")
		if live != final || !strings.Contains(live, "\x1b[") {
			t.Errorf("%s: %q vs %q", lang, live, final)
		}
	}
}

func TestHighlightState(t *testing.T) {
	var tr transcript
	tr.feed("```go\n/* start\nreturn */", false, 80)
	if !tr.comment || !strings.Contains(tr.preview(80)[0], dim.Render("return */")) || !tr.comment {
		t.Fatal("preview changed comment state")
	}
	out := tr.feed("\nreturn 1\n/* end\n```\n```unknown\nreturn 2\n```", true, 80)
	if !strings.Contains(out[1], accent.Render("return")) || out[len(out)-1] != "  return 2" {
		t.Fatal(out)
	}
}
