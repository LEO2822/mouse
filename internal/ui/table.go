package ui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

func isRow(s string) bool { return strings.HasPrefix(s, "|") && strings.Count(s, "|") > 1 }
func cells(line string) []string {
	line = strings.TrimPrefix(strings.TrimSpace(line), "|")
	var cols []string
	start := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '`':
			if end := strings.IndexByte(line[i+1:], '`'); end >= 0 {
				i += end + 1
			}
		case '|':
			cols = append(cols, strings.ReplaceAll(line[start:i], "\\|", "|"))
			start = i + 1
		}
	}
	if start < len(line) || len(cols) == 0 {
		cols = append(cols, strings.ReplaceAll(line[start:], "\\|", "|"))
	}
	return cols
}
func divider(s string) bool {
	for _, cell := range cells(s) {
		dashes := strings.Trim(strings.TrimSpace(cell), ":")
		if len(dashes) < 1 || strings.Trim(dashes, "-") != "" {
			return false
		}
	}
	return true
}

func (t *transcript) flushTable(width int) []string {
	lines := t.table
	t.table = nil
	if len(lines) < 2 || !divider(lines[1]) {
		return lines
	}
	return drawTable(lines, width)
}

// Keep the last complete table on screen while a cell is growing.
func (t transcript) holdRow() bool {
	if t.fence != "" || !strings.HasPrefix(t.partial, "|") {
		return false
	}
	return len(t.table) == 0 || !strings.HasSuffix(strings.TrimSpace(t.partial), "|") ||
		strings.TrimSpace(t.partial) == "|" || len(cells(t.partial)) != len(cells(t.table[0]))
}

func (t transcript) preview(width int) []string {
	s := clean(t.partial)
	lines := t.table
	if t.fence == "" && strings.HasPrefix(s, "|") {
		if !t.holdRow() {
			lines = append(slices.Clone(lines), s)
		}
		s = ""
	}
	out := drawTable(lines, width)
	if s != "" {
		if text := t.format(s, true, width); text != "" {
			out = append(out, text)
		}
	}
	return out
}

func drawTable(lines []string, width int) []string {
	if len(lines) == 0 {
		return nil
	}
	sizes := make([]int, len(cells(lines[0])))
	var rows [][]string
	for i, line := range lines {
		if i == 1 && divider(line) {
			continue
		}
		cols := cells(line)
		if len(cols) > len(sizes) {
			return lines
		}
		for len(cols) < len(sizes) {
			cols = append(cols, "")
		}
		for j, s := range cols {
			label := rich(strings.TrimSpace(s), false)
			cols[j] = label
			sizes[j] = max(sizes[j], lipgloss.Width(label), 3)
		}
		rows = append(rows, cols)
	}
	// Keep short columns intact and share remaining space among wider cells.
	budget := width - 1 - 3*len(sizes)
	if budget < 3*len(sizes) {
		var simple []string
		for i, row := range rows {
			text := strings.Join(row, dim.Render(" · "))
			if i == 0 {
				text = bold.Render(text)
			}
			simple = append(simple, text)
		}
		return simple
	}
	ordered := slices.Clone(sizes)
	slices.Sort(ordered)
	for i, n := range ordered {
		share := budget / (len(sizes) - i)
		if n <= share {
			budget -= n
			continue
		}
		for j, size := range sizes {
			sizes[j] = min(size, share)
		}
		break
	}
	var parts []string
	for _, n := range sizes {
		parts = append(parts, strings.Repeat("─", n+2))
	}
	out := []string{dim.Render("┌" + strings.Join(parts, "┬") + "┐")}
	for i, row := range rows {
		if i == 1 {
			out = append(out, dim.Render("├"+strings.Join(parts, "┼")+"┤"))
		}
		columns := make([][]string, len(row))
		height := 1
		for j, s := range row {
			columns[j] = strings.Split(lipgloss.Wrap(s, sizes[j], ""), "\n")
			height = max(height, len(columns[j]))
		}
		for y := 0; y < height; y++ {
			var line strings.Builder
			line.WriteString(dim.Render("│"))
			for j, c := range columns {
				cell := ""
				if y < len(c) {
					cell = c[y]
				}
				if i == 0 {
					cell = bold.Render(cell)
				}
				line.WriteString(" " + cell + strings.Repeat(" ", max(1, sizes[j]-lipgloss.Width(cell)+1)) + dim.Render("│"))
			}
			out = append(out, line.String())
		}
	}
	return append(out, dim.Render("└"+strings.Join(parts, "┴")+"┘"))
}
