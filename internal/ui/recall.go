package ui

const maxPrompts = 100

// Offset zero is the unsent draft. Edits belong to this browsing session only.
type promptHistory struct {
	items  []string
	offset int
	drafts map[int]string
}

func (h *promptHistory) reset() {
	h.offset = 0
	h.drafts = nil
}

func (h *promptHistory) add(text string) {
	h.reset()
	if text == "" || len(h.items) > 0 && h.items[len(h.items)-1] == text {
		return
	}
	if len(h.items) == maxPrompts {
		h.items[0] = ""
		h.items = h.items[1:]
	}
	h.items = append(h.items, text)
}

func (e *editor) browse(up bool) bool {
	p := &e.prompt
	if e.masked || p.HasSelection() {
		return false
	}
	h := &e.prompts
	line := p.LineInfo()
	next := h.offset
	if up {
		if p.Line() > 0 || line.RowOffset > 0 {
			return false
		}
		if p.Column() != 0 {
			p.MoveToBegin()
			return true
		}
		if next == len(h.items) {
			return true
		}
		next++
	} else {
		if p.Line() != p.LineCount()-1 || line.RowOffset+1 < line.Height {
			return false
		}
		col := p.Column()
		p.MoveToEnd()
		if p.Column() != col || next == 0 {
			return true
		}
		next--
	}

	if h.drafts == nil {
		h.drafts = make(map[int]string)
	}
	value := p.Value()
	if h.offset == 0 || value != h.items[len(h.items)-h.offset] {
		h.drafts[h.offset] = value
	} else {
		delete(h.drafts, h.offset)
	}
	text, ok := h.drafts[next]
	if !ok {
		text = h.items[len(h.items)-next]
	}
	p.SetValue(text)
	h.offset = next
	if next == 0 {
		h.reset()
	}
	return true
}
