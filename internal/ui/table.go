package ui

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
)

func isRow(s string) bool { return strings.HasPrefix(s, "|") && strings.Count(s, "|") > 1 }
func cells(line string) []string {
	return strings.Split(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "|"), "|"), "|")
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
	return drawTable(lines, width, false)
}

func (t transcript) preview(width int) []string {
	s := clean(t.partial)
	if !t.code && (len(t.table) > 0 || strings.HasPrefix(s, "|")) {
		lines := append([]string(nil), t.table...)
		if len(lines) == 1 && strings.Trim(s, " |:-") == "" {
			s = ""
		}
		if strings.HasPrefix(s, "|") {
			lines = append(lines, s)
			s = ""
		}
		out := drawTable(lines, width, true)
		if s != "" {
			out = append(out, t.format(s, true))
		}
		return out
	}
	if s == "" {
		return nil
	}
	return []string{t.format(s, true)}
}

func drawTable(lines []string, width int, live bool) []string {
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
			label := rich(strings.TrimSpace(s), live && i == len(lines)-1)
			cols[j] = label
			sizes[j] = max(sizes[j], lipgloss.Width(label), 3)
		}
		rows = append(rows, cols)
	}
	// Keep short columns intact and share remaining space among wider cells.
	budget := width - 1 - 3*len(sizes)
	if budget < 3*len(sizes) {
		return lines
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
