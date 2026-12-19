package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mouse/internal/agent"
)

func TestMentionSubmission(t *testing.T) {
	m := queueApp(t)
	m.dir = t.TempDir()
	const prompt = `Read @"a file" @main.go, @main.go. me@here.com @@skip`
	if got := mentions(prompt); !slices.Equal(got, []string{"a file", "main.go"}) {
		t.Fatal(got)
	}
	write := func(path, body string) {
		if err := os.WriteFile(filepath.Join(m.dir, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("main.go", "first version")
	m.prompt.SetValue(prompt)
	m.followUp(false)
	if m.notice == "" || len(m.queue) != 0 || m.prompt.Value() != prompt {
		t.Fatal("lost draft on missing file")
	}
	write("a file", "notes")
	m.followUp(false)
	write("main.go", "edited")
	draft := m.queue[0]
	if !strings.Contains(draft.files, "first version") || !strings.Contains(draft.files, "notes") || strings.Contains(m.View().Content, "first version") {
		t.Fatal("missing snapshot or leaked file")
	}
	turn := draft.forHistory(agent.Turn{ContextTokens: 400, Messages: []agent.Message{{Role: "user", Text: draft.text + draft.files}}})
	if turn.Messages[0].Text != prompt || turn.ContextTokens != 0 {
		t.Fatal(turn)
	}
	write("main.go", strings.Repeat("a", fileLimit))
	write("a file", strings.Repeat("b", fileLimit))
	if _, err := attach(m.dir, mentions(prompt)); err == nil {
		t.Fatal("combined limit")
	}
	write(".gitignore", "main.go\n")
	if err := exec.Command("git", "init", "-q", m.dir).Run(); err != nil {
		t.Fatal(err)
	}
	m.turn = nil
	m.prompt.SetValue("@main.go")
	if m.submit() != nil || !strings.Contains(m.notice, "ignored") || m.prompt.Value() != "@main.go" {
		t.Fatal(m.notice)
	}
}
