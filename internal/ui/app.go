package ui

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"mouse/internal/agent"
	"mouse/internal/auth"
)

const Version = "0.2.0"

type App struct {
	account
	editor
	popup            menu
	selectedProvider string
	catalog          map[string]agent.Model
	width, height    int
	notice           string
	busy             context.CancelFunc
	turn             *active
	queue            []submission
	files            *fileMenu
	stash            stash
	interruptUntil   time.Time
}

func New(root, dir string) (*App, error) {
	a, err := openAccount(root, dir)
	if err != nil {
		return nil, err
	}
	m := &App{account: a, editor: newEditor(), width: 80, height: 24}
	m.stash, err = openStash(root, dir)
	if err != nil {
		m.notice = "Could not load the stash"
	}
	m.resize(80)
	if a.Provider == "" || a.Model == "" {
		m.popup = providerMenu(true)
	}
	return m, nil
}

func (m *App) Init() tea.Cmd {
	return tea.Println(bold.Render("mouse") + dim.Render(" v"+Version+" · /help for commands"))
}
func (m *App) View() tea.View {
	above := "\n"
	drafts := m.stashView()
	picker := ""
	if m.files != nil && len(m.files.rows) > 0 && (m.turn == nil || m.turn.approval == nil) {
		picker = m.files.render(m.width, m.height-m.prompt.Height()+1)
	}
	if m.turn != nil {
		queue := m.queueLine()
		height := m.height - strings.Count(picker, "\n") - strings.Count(drafts, "\n")
		height -= strings.Count(queue, "\n")
		above = m.turn.display(m.width, height) + "\n" + queue
	}
	above += drafts
	if m.notice != "" {
		above += "  " + warn.Render(clip(m.notice, inner(m.width))) + "\n"
	}
	if picker != "" {
		return m.render(above, picker)
	}
	if m.popup.title == "" && !m.masked && (m.turn == nil || m.turn.approval == nil) {
		if paths := mentions(m.prompt.Value()); len(paths) > 0 {
			above += "  " + dim.Render(clip("Attach · "+strings.Join(paths, ", "), inner(m.width))) + "\n"
		}
	}
	mode := m.Mode
	if mode == agent.Full {
		mode = warn.Render(mode)
	}
	effort := ""
	if m.Effort != "" && m.width > len(m.Mode)+len(m.Effort)+10 {
		effort = " · " + clean(m.Effort)
	}
	status := mode + dim.Render(" · "+clip(m.Model, max(1, m.width-len(m.Mode)-len(effort)-4))+effort)
	if m.Model != "" && !time.Now().Before(m.interruptUntil) {
		status = m.withContext(status)
	}
	switch {
	case m.turn != nil && !m.turn.stopping:
		if time.Now().Before(m.interruptUntil) {
			hint := "esc again to interrupt"
			gap := m.width - 1 - lipgloss.Width(status) - len(hint)
			if gap >= 2 {
				status += strings.Repeat(" ", gap) + dim.Render(hint)
			} else {
				status = dim.Render(clip(hint, m.width-1))
			}
		}
	case m.busy != nil:
		status = dim.Render(clip("Connecting to "+m.selectedProvider+" · esc cancel", m.width-1))
	case m.masked:
		status = dim.Render(clip("Paste OpenRouter key · enter save · esc back", m.width-1))
	case m.popup.title != "":
		if m.popup.title == providers && m.Provider == "" {
			above += "  " + bold.Render("Welcome to Mouse") + "\n\n"
		}
		return m.render(above, m.popup.render(m.prompt.Value(), m.width, m.height-m.prompt.Height()+1))
	case m.Provider == "":
		status = dim.Render("/provider to connect")
	}
	return m.render(above, "\n"+status)
}
func (m *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		m.resize(v.Width)
		if m.turn != nil {
			m.turn.rows = replyLines(m.turn.lines, m.width)
			m.turn.prepareTail(m.width)
		}
	case fileList:
		if m.files == v.target {
			m.files.paths = v.paths
			m.files.filter(m.files.query)
		}
		return m, nil
	case copied:
		if v.err != nil {
			m.notice = "Clipboard unavailable"
		} else {
			m.notice = "Copied last reply"
		}
		return m, nil
	case catalog:
		m.busy()
		m.busy = nil
		if m.popup.title == efforts && v.err != nil {
			m.popup = menu{}
			if !errors.Is(v.err, context.Canceled) {
				m.notice = clean(v.err.Error())
			}
		} else if errors.Is(v.err, auth.ErrLogin) && v.name == auth.Router && os.Getenv("OPENROUTER_API_KEY") == "" {
			m.masked = true
			m.notice = "Enter a valid OpenRouter key"
		} else if v.err != nil {
			m.notice = clean(v.err.Error())
			m.popup = providerMenu(false)
		} else {
			m.catalog = make(map[string]agent.Model, len(v.list))
			for _, model := range v.list {
				m.catalog[model.ID] = model
			}
			if m.popup.title == efforts {
				m.keepModel()
				m.openEffort()
			} else {
				m.popup = modelMenu(v.list, m.Model)
				m.popup.caption = v.name
			}
		}
	case tea.KeyPressMsg:
		return m, m.key(v)
	case pulse:
		if m.turn != nil && v.start == m.turn.start {
			return m, m.turn.tick()
		}
	case agent.Event:
		if v.Steered != "" && !m.turn.stopping {
			m.prompts.add(v.Steered)
		}
		if v.Approval != nil {
			m.stash.open = false
		}
		return m, m.turn.receive(v, m.width, m.height)
	case finished:
		return m, m.finishTurn(v)
	default:
		if _, pasted := msg.(tea.PasteMsg); pasted {
			m.interruptUntil = time.Time{}
		}
		if !m.stash.open && m.busy == nil && (m.turn == nil || m.turn.approval == nil) {
			return m, m.typeInput(msg)
		}
	}
	return m, nil
}
func (m *App) typeInput(msg tea.Msg) tea.Cmd {
	row, col := m.prompt.Line(), m.prompt.Column()
	prev := m.prompt.Value()
	cmd := m.edit(msg)
	query := m.prompt.Value()
	if prev == query {
		if row != m.prompt.Line() || col != m.prompt.Column() || m.prompt.HasSelection() {
			m.files = nil
		}
		return cmd
	}
	m.notice = ""
	m.popup.pos = 0
	if m.turn == nil && (m.popup.title == "" || m.popup.title == commands) {
		if strings.HasPrefix(query, "/") && !strings.ContainsAny(query, " \n") {
			m.popup = commandMenu()
		} else {
			m.popup = menu{}
		}
	}
	return tea.Batch(cmd, m.suggestFiles())
}

func (m *App) key(k tea.KeyPressMsg) tea.Cmd {
	key := k.String()
	armed := time.Now().Before(m.interruptUntil)
	m.interruptUntil = time.Time{}
	if key == "esc" && armed && m.turn == nil {
		// The reply ended between presses. Preserve the next draft.
		return nil
	}
	if m.busy != nil {
		if key == "esc" || key == "ctrl+c" {
			m.busy()
		}
		return nil
	}
	if m.stashKey(key) || m.fileKey(key) {
		return nil
	}
	if m.turn != nil {
		t := m.turn
		if key == "esc" && !armed && !t.stopping {
			m.interruptUntil = time.Now().Add(1500 * time.Millisecond)
			return nil
		}
		if key == "esc" || key == "ctrl+c" {
			t.stopping = true
			t.approval = nil
			t.cancel()
			return nil
		}
		if t.approval != nil {
			if key == "n" || key == "enter" || key == "ctrl+y" && t.allow(m.width, m.height) {
				t.approval <- key == "ctrl+y"
				t.approval = nil
				t.command = ""
			}
			return nil
		}
		if key == "ctrl+g" && len(m.queue) > 0 {
			m.editQueued()
			return nil
		}
		if key == "up" && t.steering != nil && m.prompt.Value() == "" {
			select {
			case <-t.inbox:
				m.prompt.SetValue(t.steering.text)
				t.steering = nil
				m.prompts.reset()
				m.notice = ""
			default:
			}
			return nil
		}
		if key == "enter" || key == "ctrl+t" {
			m.followUp(key == "enter")
			return nil
		}
	}
	if m.popup.parent != nil && (key == "esc" || key == "left" && m.prompt.Value() == "") {
		parent := m.popup.parent
		m.popup = parent.picker
		m.prompt.SetValue(parent.query)
		return nil
	}
	switch key {
	case "right":
		if m.popup.title == models && m.prompt.Column() == len([]rune(m.prompt.Value())) {
			m.pickModelEffort()
			return nil
		}
	case "ctrl+c", "ctrl+d":
		if m.turn == nil {
			return tea.Quit
		}
	case "esc":
		m.notice = ""
		m.prompts.reset()
		m.prompt.Reset()
		if m.masked || m.popup.title == models && m.selectedProvider != m.Provider {
			m.popup = providerMenu(m.Provider == "")
		} else {
			m.popup = menu{}
		}
		m.masked = false
		m.secret.Reset()
		return nil
	case "up", "down", "tab", "shift+tab":
		if m.popup.title != "" {
			by := 1
			if key == "up" || key == "shift+tab" {
				by = -1
			}
			m.popup.move(by, len(m.popup.filter(m.prompt.Value())))
			return nil
		}
		if (key == "up" || key == "down") && m.browse(key == "up") {
			m.notice = ""
			return nil
		}
	case "shift+enter", "alt+enter", "ctrl+j":
		if !m.masked && m.popup.title == "" {
			return m.typeInput(tea.KeyPressMsg{Code: tea.KeyEnter})
		}
		return nil
	case "enter":
		return m.submit()
	}
	return m.typeInput(k)
}

func (m *App) submit() tea.Cmd {
	m.notice = ""
	if m.masked {
		key := strings.TrimSpace(m.secret.Value())
		if key == "" {
			return nil
		}
		m.secret.Reset()
		m.masked = false
		return m.load(auth.Router, key, false)
	}
	input := m.prompt.Value()
	if m.popup.title == "" && strings.HasPrefix(input, "/") && !strings.ContainsAny(input, " \n") {
		m.popup = commandMenu()
	}
	if m.popup.title != "" {
		rows := m.popup.filter(input)
		if len(rows) == 0 {
			return nil
		}
		row := rows[m.popup.pos]
		title := m.popup.title
		parent := m.popup.parent
		m.popup = menu{}
		m.prompts.reset()
		m.prompt.Reset()
		if parent != nil {
			return m.selectModel(parent.model, row.id)
		}
		return m.choose(title, row)
	}
	if strings.TrimSpace(input) == "" {
		return nil
	}
	if m.Provider == "" {
		m.popup = providerMenu(true)
		m.prompt.Reset()
		return nil
	}
	draft, ok := m.prepare(input)
	if !ok {
		return nil
	}
	m.prompts.add(input)
	m.prompt.Reset()
	var cmd tea.Cmd
	m.turn, cmd = draft.start(m.account, m.width)
	return cmd
}
