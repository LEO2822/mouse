package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"mouse/internal/agent"
)

type clearTest struct {
	*App
	cmd tea.Cmd
}

func (c clearTest) Init() tea.Cmd { return tea.Sequence(c.cmd, tea.Quit) }

func TestClearKeepsHistory(t *testing.T) {
	m, err := New(t.TempDir(), "project")
	if err != nil {
		t.Fatal(err)
	}
	m.popup = menu{}
	m.prompts.add("hello")
	if err := m.history.Append(agent.Turn{Messages: []agent.Message{{Role: "assistant", Text: "reply"}}}); err != nil {
		t.Fatal(err)
	}
	m.Update(tea.PasteMsg{Content: "/clear"})
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || len(m.prompts.items) != 1 || len(m.history.Messages()) != 1 || m.prompt.Value() != "" {
		t.Fatal("clear must only change the visible screen")
	}
	var output strings.Builder
	p := tea.NewProgram(clearTest{m, cmd}, tea.WithInput(nil), tea.WithOutput(&output))
	if _, err = p.Run(); err != nil || !strings.Contains(output.String(), "\x1b[H\x1b[2J") {
		t.Fatalf("missing full viewport clear: %q %v", output.String(), err)
	}
}

func TestCopyReply(t *testing.T) {
	m, err := New(t.TempDir(), "project")
	if err != nil {
		t.Fatal(err)
	}
	if m.choose(commands, option{id: "/copy"}) != nil || m.notice == "" {
		t.Fatal("copied empty history")
	}
	const md = "**hello**\n\n`test`"
	turn := agent.Turn{Messages: []agent.Message{{Role: "tool", Text: "output"}, {Role: "assistant", Text: md}}}
	if err = m.history.Append(turn); err != nil {
		t.Fatal(err)
	}
	m.choose(commands, option{id: "/new"})
	if m.history.LastReply() != "" {
		t.Fatal("leaked previous reply")
	}
	m.choose(commands, option{id: "/resume"})
	if err = m.history.Append(agent.Turn{Compacted: true, Messages: []agent.Message{{Role: "assistant", Text: "summary"}}}); err != nil {
		t.Fatal(err)
	}
	var got string
	cmd := m.copyReply(func(s string) error { got = s; return nil })
	m.Update(cmd())
	if got != md || m.notice != "Copied last reply" {
		t.Fatal(got, m.notice)
	}
	m.Update(m.copyReply(func(string) error { return errors.New("unavailable") })())
	if m.notice != "Clipboard unavailable" {
		t.Fatal(m.notice)
	}
}
