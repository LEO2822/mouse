package agent

import (
	"strings"
	"testing"
)

func TestHistory(t *testing.T) {
	root := t.TempDir()
	h := NewHistory(root, "here", "A")
	for i := 0; i < 4; i++ {
		if err := h.Append(Turn{Messages: []Message{{Role: "user", Text: strings.Repeat("a", 100000)}, {Role: "assistant", Text: "ok"}}}); err != nil {
			t.Fatal(err)
		}
	}
	restored, e := Resume(root, "here", "A")
	if e != nil || len(restored.Messages()) != 4 || len(h.Messages()) != 4 {
		t.Fatal(e)
	}
	if _, e := Resume(root, "here", "B"); e == nil {
		t.Fatal("shared across providers")
	}
	if _, e := Resume(root, "other", "A"); e == nil {
		t.Fatal("shared across projects")
	}
}
