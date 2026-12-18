package ui

import (
	"mouse/internal/agent"
	"strings"
	"testing"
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
