package ui

import (
	"fmt"
	"strings"
	"time"
)

func (m *App) showStash() {
	m.notice = ""
	if err := m.stash.reload(); err != nil {
		m.notice = "Could not load the stash"
		return
	}
	m.stash.open = len(m.stash.items) > 0
	if !m.stash.open {
		m.notice = "Stash empty · alt+s saves a draft"
	}
}

func (m *App) stashKey(key string) bool {
	s := &m.stash
	if m.masked || m.popup.title != "" && m.popup.title != commands || m.turn != nil && m.turn.approval != nil {
		return false
	}
	if !s.open {
		switch key {
		case "alt+s", "ctrl+s":
			if m.prompt.Value() == "" {
				m.showStash()
				return true
			}
			if err := s.save(m.prompt.Value()); err != nil {
				if s.open {
					m.files = nil
					m.popup = menu{}
				}
				m.notice = clean(err.Error())
				return true
			}
			m.popup = menu{}
			m.files = nil
			m.prompts.reset()
			m.prompt.Reset()
			m.notice = ""
			return true
		case "tab":
			if m.prompt.Value() != "" || len(s.items) == 0 {
				return false
			}
			s.pos = 0
		default:
			return false
		}
	}
	n := len(s.items)
	switch key {
	case "up", "shift+tab":
		s.pos = (s.pos + n - 1) % n
	case "down":
		s.pos = (s.pos + 1) % n
	case "enter", "tab", "delete", "ctrl+d":
		restore := key == "enter" || key == "tab"
		if restore && m.prompt.Value() != "" {
			m.notice = "Stash your current draft first"
			return true
		}
		text := s.items[s.pos].text
		if err := s.remove(); err != nil {
			m.showStash()
			m.notice = "Draft unavailable · stash refreshed"
			return true
		}
		m.notice = ""
		if restore {
			s.open = false
			m.prompts.reset()
			m.prompt.SetValue(text)
		}
	case "esc", "ctrl+c", "alt+s", "ctrl+s":
		s.open = false
		m.notice = ""
	}
	return true
}

func (item stashed) preview() string {
	if len(item.text) <= 512 {
		return item.text
	}
	end := 512
	for end > 0 && item.text[end]&0xc0 == 0x80 {
		end--
	}
	return item.text[:end] + "…"
}

func (m *App) stashView() string {
	s := m.stash
	n := len(s.items)
	if n == 0 || m.masked || m.popup.title != "" || m.busy != nil || m.turn != nil && m.turn.approval != nil {
		return ""
	}
	w := inner(m.width)
	label := fmt.Sprintf("Stash %d", n)
	if !s.open {
		if m.prompt.Value() == "" {
			label += " · tab restore · " + s.items[0].preview()
		}
		return "  " + dim.Render(clip(label, w)) + "\n"
	}
	lines := []string{"  " + dim.Render(clip(label+" · ↑↓ move · enter restore · ctrl+d delete · esc close", w))}
	count := min(5, n, max(1, m.height-14))
	start := min(max(0, s.pos-count/2), n-count)
	for i := start; i < start+count; i++ {
		item := s.items[i]
		age := "just now"
		if elapsed := time.Since(item.saved); elapsed >= time.Minute {
			age = fmt.Sprintf("%dm ago", int(elapsed.Minutes()))
			if elapsed >= time.Hour {
				age = item.saved.Format("Jan 2 15:04")
			}
		}
		name := clip(item.preview(), max(1, w-len(age)-2))
		row := clip(name+"  "+age, w)
		if i == s.pos {
			lines = append(lines, accent.Render("› ")+bold.Render(row))
		} else {
			lines = append(lines, "  "+dim.Render(row))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}
