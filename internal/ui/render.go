package ui

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

var (
	bold    = lipgloss.NewStyle().Bold(true)
	dim     = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	accent  = lipgloss.NewStyle().Foreground(lipgloss.Color("#CB8DFF"))
	mint    = lipgloss.NewStyle().Foreground(lipgloss.Color("#58C9AC"))
	warn    = lipgloss.NewStyle().Foreground(lipgloss.Color("#E79B57"))
	codeInk = lipgloss.NewStyle().Foreground(lipgloss.Color("#9EC5DB"))
)

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) {
			return -1
		}
		return r
	}, s)
}
func clip(s string, width int) string {
	s = strings.ReplaceAll(clean(s), "\n", " ")
	if lipgloss.Width(s) <= width {
		return s
	}
	return lipgloss.NewStyle().MaxWidth(max(1, width-1)).Render(s) + "…"
}

// Resizing must not change where a paragraph is split during playback.
const maxPartialBytes = 8 << 10

type transcript struct {
	comment  bool
	fence    string
	language string
	partial  string
	table    []string
}

// A longer fence can contain literal examples of shorter fences.
func (t *transcript) boundary(s string) bool {
	line := strings.TrimLeft(s, " ")
	if len(s)-len(line) > 3 || len(line) < 3 || (line[0] != '`' && line[0] != '~') {
		return false
	}
	rest := strings.TrimLeft(line, line[:1])
	mark := line[:len(line)-len(rest)]
	if len(mark) < 3 {
		return false
	}
	if t.fence != "" {
		if !strings.HasPrefix(mark, t.fence) || strings.TrimSpace(rest) != "" {
			return false
		}
		t.fence, t.language, t.comment = "", "", false
		return true
	}
	if mark[0] == '`' && strings.Contains(rest, "`") {
		return false
	}
	t.fence = mark
	if fields := strings.Fields(rest); len(fields) > 0 {
		t.language = fields[0]
	}
	return true
}

func (t *transcript) line(s string, width int) []string {
	s = clean(s)
	if t.fence == "" && isRow(s) && len(t.table) < 80 {
		t.table = append(t.table, s)
		return nil
	}
	out := t.flushTable(width)
	if t.boundary(s) {
		if t.language != "" {
			out = append(out, dim.Render("  "+t.language))
		}
		return out
	}
	return append(out, t.format(s, false, width))
}

func (t *transcript) format(s string, partial bool, width int) string {
	if partial {
		mark := strings.TrimLeft(s, " ")
		if t.boundary(s) || mark == "`" || mark == "``" || mark == "~" || mark == "~~" {
			return ""
		}
	}
	if t.fence != "" {
		s = "  " + t.highlight(s)
	} else if len(s) >= 3 && (s[0] == '-' || s[0] == '*' || s[0] == '_') && strings.Trim(s, s[:1]) == "" {
		if partial && s[0] != '-' {
			return ""
		}
		s = dim.Render(strings.Repeat("─", min(48, width)))
	} else {
		s = paragraph(s, partial)
	}
	return s
}

func (t *transcript) feed(delta string, finish bool, width int) []string {
	lines := strings.Split(t.partial+delta, "\n")
	t.partial = lines[len(lines)-1]
	var out []string
	for _, s := range lines[:len(lines)-1] {
		out = append(out, t.line(s, width)...)
	}
	// Flush large lines in chunks so a one-line response never grows the draft view indefinitely.
	for len(t.partial) > maxPartialBytes {
		cut := maxPartialBytes
		for !utf8.RuneStart(t.partial[cut]) {
			cut--
		}
		if space := strings.LastIndexByte(t.partial[:cut], ' '); space > maxPartialBytes/2 {
			cut = space + 1
		}
		out = append(out, t.line(t.partial[:cut], width)...)
		t.partial = t.partial[cut:]
	}
	if finish {
		if t.partial != "" {
			out = append(out, t.line(t.partial, width)...)
		}
		out = append(out, t.flushTable(width)...)
		*t = transcript{}
	}
	return out
}
func inner(w int) int { return max(1, w-3) }

func note(text string, width int, style lipgloss.Style) string {
	return "\n" + strings.Join(replyLines([]string{style.Render(clean(text))}, width), "\n")
}

func question(s string, w int) string {
	lines := strings.Split(lipgloss.Wrap(clean(s), inner(w), ""), "\n")
	for i, v := range lines {
		lines[i] = dim.Render("│ ") + bold.Render(v)
	}
	return strings.Join(lines, "\n")
}

func replyLines(lines []string, w int) []string {
	var rows []string
	for _, line := range lines {
		for v := range strings.SplitSeq(lipgloss.Wrap(line, inner(w), ""), "\n") {
			if v != "" {
				v = "  " + v
			}
			rows = append(rows, v)
		}
	}
	return rows
}
func usage(in, out int) string {
	if in+out == 0 {
		return ""
	}
	return fmt.Sprintf(" (↑%d ↓%d)", in, out)
}
