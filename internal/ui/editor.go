package ui

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type editor struct {
	prompt textarea.Model
	secret textinput.Model
	masked bool
}

func newEditor() editor {
	p := textarea.New()
	p.ShowLineNumbers = false
	p.Prompt = "┃ "
	p.DynamicHeight = true
	p.MinHeight = 1
	p.MaxHeight = 6
	p.MaxContentHeight = 4096
	p.CharLimit = 32768
	p.SetHeight(1)
	p.SetVirtualCursor(false)
	style := p.Styles()
	style.Focused.CursorLine = lipgloss.NewStyle()
	style.Focused.Prompt = accent
	style.Cursor.Color = lipgloss.Color("#CE87FC")
	p.SetStyles(style)
	p.Focus()
	s := textinput.New()
	s.SetVirtualCursor(false)
	s.Prompt = "┃ "
	s.EchoMode = textinput.EchoPassword
	s.EchoCharacter = '•'
	s.CharLimit = 1024
	s.Focus()
	return editor{prompt: p, secret: s}
}
func (e *editor) resize(w int) {
	e.prompt.SetWidth(max(6, w-1))
	e.secret.SetWidth(max(4, w-4))
}

func (e *editor) edit(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	if e.masked {
		e.secret, cmd = e.secret.Update(msg)
	} else {
		e.prompt, cmd = e.prompt.Update(msg)
	}
	return cmd
}
func (e *editor) render(above, below string) tea.View {
	content, cursor := e.prompt.View(), e.prompt.Cursor()
	if e.masked {
		content, cursor = e.secret.View(), e.secret.Cursor()
	}
	v := tea.NewView(above + content + "\n" + below)
	if cursor != nil {
		cursor.Y += strings.Count(above, "\n")
	}
	v.Cursor = cursor
	return v
}
