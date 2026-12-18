package ui

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
)

var (
	bold   = lipgloss.NewStyle().Bold(true)
	dim    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	accent = lipgloss.NewStyle().Foreground(lipgloss.Color("#CB8DFF"))
	mint   = lipgloss.NewStyle().Foreground(lipgloss.Color("#58C9AC"))
	warn   = lipgloss.NewStyle().Foreground(lipgloss.Color("#E79B57"))
	inline = regexp.MustCompile("\\*\\*[^*]+\\*\\*|\x60[^\x60]+\x60")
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

func rich(s string) string {
	return inline.ReplaceAllStringFunc(s, func(v string) string {
		if strings.HasPrefix(v, "**") {
			return bold.Render(v[2 : len(v)-2])
		}
		return mint.Render(v[1 : len(v)-1])
	})
}

type transcript struct {
	code    bool
	partial string
	table   []string
}

func (t *transcript) line(s string, width int) []string {
	s = clean(s)
	if !t.code && strings.HasPrefix(s, "|") && strings.Count(s, "|") > 1 && len(t.table) < 80 {
		t.table = append(t.table, s)
		return nil
	}
	out := t.flushTable(width)
	if strings.HasPrefix(s, "```") {
		t.code = !t.code
		if t.code {
			s = dim.Render("  " + strings.TrimSpace(s[3:]))
		} else {
			s = ""
		}
	} else if t.code {
		s = "  " + s
	} else if strings.HasPrefix(s, "#") {
		s = bold.Render(strings.TrimLeft(s, "# "))
	} else {
		s = rich(s)
		if strings.HasPrefix(s, "* ") || strings.HasPrefix(s, "- ") {
			s = "• " + s[2:]
		}
	}
	return append(out, s)
}

func (t *transcript) flushTable(width int) []string {
	lines := t.table
	t.table = nil
	if len(lines) < 2 || !strings.Contains(lines[1], "---") {
		return lines
	}
	var sizes []int
	var rows [][]string
	for i, line := range lines {
		if i == 1 {
			continue
		}
		cols := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if i == 0 {
			sizes = make([]int, len(cols))
		}
		if len(cols) != len(sizes) {
			return lines
		}
		for j, s := range cols {
			cols[j] = rich(strings.TrimSpace(s))
			sizes[j] = max(sizes[j], lipgloss.Width(cols[j]))
		}
		rows = append(rows, cols)
	}
	var parts []string
	total := 1
	for _, n := range sizes {
		total += n + 3
		parts = append(parts, strings.Repeat("─", n+2))
	}
	if total > width {
		return lines
	}
	out := []string{dim.Render("┌" + strings.Join(parts, "┬") + "┐")}
	for i, row := range rows {
		if i == 1 {
			out = append(out, dim.Render("├"+strings.Join(parts, "┼")+"┤"))
		}
		s := dim.Render("│")
		for j, v := range row {
			if i == 0 {
				v = bold.Render(v)
			}
			s += " " + v + strings.Repeat(" ", sizes[j]-lipgloss.Width(v)+1) + dim.Render("│")
		}
		out = append(out, s)
	}
	return append(out, dim.Render("└"+strings.Join(parts, "┴")+"┘"))
}

func (t *transcript) feed(delta string, finish bool, width int) []string {
	lines := strings.Split(t.partial+delta, "\n")
	t.partial = lines[len(lines)-1]
	var out []string
	for _, s := range lines[:len(lines)-1] {
		out = append(out, t.line(s, width)...)
	}
	// Flush large lines in chunks so a one-line response never grows the draft view indefinitely.
	for limit := max(256, width*4); len(t.partial) > limit; {
		cut := limit
		for !utf8.RuneStart(t.partial[cut]) {
			cut--
		}
		if space := strings.LastIndexByte(t.partial[:cut], ' '); space > limit/2 {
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
func (t transcript) live(width int) string {
	rows := append([]string(nil), t.table[max(0, len(t.table)-6):]...)
	if t.partial != "" {
		rows = append(rows, clean(t.partial))
	}
	if len(rows) == 0 {
		return ""
	}
	wrapped := strings.Split(lipgloss.Wrap(strings.Join(rows, "\n"), max(1, width-1), ""), "\n")
	return strings.Join(wrapped[max(0, len(wrapped)-6):], "\n") + "\n"
}
func usage(in, out int) string {
	if in+out == 0 {
		return ""
	}
	return fmt.Sprintf("  ↑%d ↓%d", in, out)
}
