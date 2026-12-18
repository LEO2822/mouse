package ui

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"mouse/internal/agent"
)

func TestMenu(t *testing.T) {
	m := commandMenu()
	if rows := m.filter("/pro"); len(rows) != 1 || rows[0].id != "/provider" {
		t.Fatal(rows)
	}
	m.move(-1, len(m.items))
	if m.items[m.pos].id != "/quit" {
		t.Fatal(m.pos)
	}
	models := modelMenu([]agent.Model{{ID: "fast", Label: "Fast", Context: 128000}}, "fast")
	if !strings.Contains(models.render("fa", 80, 25), "128K") || !strings.Contains(models.render("none", 40, 10), "No matches") {
		t.Fatal(models)
	}
}

func TestFilterPreservesMenuBounds(t *testing.T) {
	for _, width := range []int{28, 40, 80, 178} {
		m := commandMenu()
		page := m.render("/", width, 22)
		for _, q := range []string{"/mode", "/provider", "/missing"} {
			filtered := m.render(q, width, 22)
			if lipgloss.Height(page) != lipgloss.Height(filtered) || lipgloss.Width(filtered) >= width {
				t.Fatalf("menu resized: %q", filtered)
			}
		}
	}
}
