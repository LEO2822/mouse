package ui

import (
	"regexp"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

type fileMenu struct {
	paths []string
	query string
	rows  []string
	pos   int
}

type fileList struct {
	target *fileMenu
	paths  []string
}

var partialFile = regexp.MustCompile(`(?:^|\s)@([^@"\s]*)$`)

func (m *App) suggestFiles() tea.Cmd {
	if m.masked || m.popup.title != "" || m.prompt.HasSelection() || !strings.Contains(m.prompt.Value(), "@") {
		m.files = nil
		return nil
	}
	line := []rune(strings.Split(m.prompt.Value(), "\n")[m.prompt.Line()])
	col := m.prompt.Column()
	match := partialFile.FindStringSubmatch(string(line[:col]))
	if match == nil || col < len(line) && line[col] != ' ' {
		m.files = nil
		return nil
	}
	if m.files != nil {
		m.files.filter(match[1])
		return nil
	}
	f := &fileMenu{query: match[1]}
	m.files = f
	dir := m.dir
	return func() tea.Msg { return fileList{f, projectFiles(dir)} }
}

func (f *fileMenu) filter(query string) {
	f.query = query
	f.rows = nil
	f.pos = 0
	q := strings.ToLower(strings.TrimPrefix(query, "./"))
	for _, path := range f.paths {
		if path == strings.TrimPrefix(query, "./") {
			f.rows = nil
			return
		}
		if strings.Contains(strings.ToLower(path), q) {
			f.rows = append(f.rows, path)
		}
	}
}

func (m *App) fileKey(key string) bool {
	f := m.files
	if f == nil || m.turn != nil && m.turn.approval != nil {
		return false
	}
	if key == "esc" && len(f.rows) > 0 {
		m.files = nil
		return true
	}
	if len(f.rows) > 0 {
		switch key {
		case "down", "up", "shift+tab":
			step := 1
			if key != "down" {
				step = -1
			}
			f.pos = (f.pos + step + len(f.rows)) % len(f.rows)
			return true
		case "tab", "enter":
			path := f.rows[f.pos]
			if strings.ContainsAny(path, " ,;:!?") || strings.HasSuffix(path, ".") || strings.HasPrefix(path, "@") {
				path = `"` + path + `"`
			}
			p := &m.prompt
			row, col := p.Line(), p.Column()
			lines := strings.Split(p.Value(), "\n")
			line := []rune(lines[row])
			before := string(line[:col-utf8.RuneCountInString(f.query)]) + path
			if col == len(line) {
				before += " "
			}
			lines[row] = before + string(line[col:])
			text := strings.Join(lines, "\n")
			if utf8.RuneCountInString(text) > p.CharLimit {
				m.notice = "Prompt too long"
				return true
			}
			p.SetValue(text)
			for p.Line() > row {
				p.CursorStart()
				p.CursorUp()
			}
			p.SetCursorColumn(utf8.RuneCountInString(before))
			m.files = nil
			m.notice = ""
			return true
		}
	}
	switch key {
	case "enter", "up", "down", "esc", "ctrl+c", "ctrl+g", "left", "right", "home", "end":
		m.files = nil
	}
	return false
}

func (f *fileMenu) render(w, h int) string {
	n := min(len(f.rows), max(1, min(5, h-13)))
	start := min(max(0, f.pos-n/2), len(f.rows)-n)
	lines := []string{dim.Render(clip("  Attach file · ↑↓ move · tab select · esc close", w-1))}
	for i := start; i < start+n; i++ {
		name := clip(f.rows[i], inner(w))
		if i == f.pos {
			lines = append(lines, accent.Render("› ")+bold.Render(name))
		} else {
			lines = append(lines, dim.Render("  "+name))
		}
	}
	return strings.Join(lines, "\n")
}
