package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/notify"
	"github.com/sagidayan/agent-cockpit/internal/recap"
)

const briefLabel = 12

type recapMsg struct {
	items []recap.Item
	cfg   config.Recap
	err   error
}

type briefState struct {
	recap.Briefing
	gathered bool
	pending  bool
	err      error
}

type briefMsg struct {
	key        string
	brief      recap.Briefing
	summarized bool
	err        error
}

func cmdRecap(m model, _ string) (model, tea.Cmd) {
	return m.openRecap()
}

func (m model) openRecap() (model, tea.Cmd) {
	m.overlay, m.recap, m.recapCursor, m.recapLoading = "recap", nil, 0, true
	m.briefs = map[string]briefState{}
	return m.showBrief(), func() tea.Msg {
		cfg, err := config.Load()
		if err != nil {
			return recapMsg{err: err}
		}
		items, err := recap.Load(time.Now())
		return recapMsg{items, cfg.Recap, err}
	}
}

func (m model) setRecap(msg recapMsg) (model, tea.Cmd) {
	m.recap, m.recapCfg, m.recapLoading, m.actionErr = msg.items, msg.cfg, false, msg.err
	var cmds []tea.Cmd
	for _, it := range msg.items {
		cmds = append(cmds, func() tea.Msg { return briefMsg{key: it.Key, brief: recap.Gather(it)} })
	}
	return m.showBrief(), tea.Batch(cmds...)
}

func (m model) setBrief(msg briefMsg) (model, tea.Cmd) {
	it, ok := m.recapItem(msg.key)
	if !ok {
		return m, nil
	}
	st := briefState{Briefing: msg.brief, gathered: true, err: msg.err}
	var cmd tea.Cmd
	if !msg.summarized && m.recapCfg.Summarize && st.Summary == "" && st.Material() {
		st.pending = true
		model := m.recapCfg.Model
		cmd = func() tea.Msg {
			b, err := recap.Summarize(context.Background(), it, msg.brief, model)
			return briefMsg{key: it.Key, brief: b, summarized: true, err: err}
		}
	}
	m.briefs[msg.key] = st
	if cur, ok := m.currentRecap(); ok && cur.Key == msg.key {
		m = m.showBrief()
	}
	return m, cmd
}

func (m model) recapItem(key string) (recap.Item, bool) {
	for _, it := range m.recap {
		if it.Key == key {
			return it, true
		}
	}
	return recap.Item{}, false
}

func (m model) currentRecap() (recap.Item, bool) {
	if m.recapCursor < 0 || m.recapCursor >= len(m.recap) {
		return recap.Item{}, false
	}
	return m.recap[m.recapCursor], true
}

func (m model) showBrief() model {
	if m.overlay == "recap" {
		m.actionErr = m.view.page(m.briefPage)
	}
	return m
}

func (m model) updateRecap(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	n := len(m.recap)
	switch msg.String() {
	case "j", "down":
		m.recapCursor = min(m.recapCursor+1, max(0, n-1))
		return m.showBrief(), nil
	case "k", "up":
		m.recapCursor = max(m.recapCursor-1, 0)
		return m.showBrief(), nil
	case "enter", "right", "l":
		it, ok := m.currentRecap()
		if !ok {
			return m, nil
		}
		if it.Section == recap.Closed {
			return m.resumeClosed(it.Closed)
		}
		m.overlay = ""
		return m.selectID(it.Pane).showSelected(), nil
	case "ctrl+c":
		return m, tea.Quit
	default:
		m.overlay = ""
		return m.showSelected(), nil
	}
}

func (m model) recapView(height int) string {
	head := []string{" " + titleStyle.Render(withIcon(icons.clock, "recap"))}
	switch {
	case m.recapLoading:
		return strings.Join(append(head, "", mutedStyle.Render("   Gathering every session's state…")), "\n")
	case len(m.recap) == 0:
		return strings.Join(append(head, "", mutedStyle.Render("   Nothing to recap: no agents running and nothing closed lately.")), "\n")
	}
	var lines []string
	at := 0
	section := recap.Section(-1)
	for i, it := range m.recap {
		if it.Section != section {
			section = it.Section
			lines = append(lines, "", " "+keyStyle.Render(strings.ToUpper(recap.Titles[section])))
		}
		if i == m.recapCursor {
			at = len(lines)
		}
		lines = append(lines, m.recapRows(i, it)...)
	}
	fit := max(1, height-len(head))
	start := max(0, min(at-2, len(lines)-fit))
	lines = append(head, lines[start:min(len(lines), start+fit)]...)
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, m.width, "…")
	}
	return strings.Join(lines, "\n")
}

func recapMeta(it recap.Item) []string {
	meta := []string{it.Project}
	if it.Lead {
		meta = append(meta, withIcon(icons.lead, "lead"))
	}
	if it.Parent != "" {
		meta = append(meta, "child of "+it.Parent)
	}
	verb := "updated "
	if it.Section == recap.Closed {
		verb = "closed "
	}
	if !it.When.IsZero() {
		meta = append(meta, verb+recap.Age(time.Since(it.When))+" ago")
	}
	return meta
}

func (m model) recapRows(i int, it recap.Item) []string {
	cursor, style := "   ", mutedStyle
	if i == m.recapCursor {
		cursor, style = " "+barStyle.Render("┃")+" ", nameStyle
	}
	rows := []string{cursor + style.Render(withIcon(icons.kinds[it.Kind], it.Name)) + "  " + subtleStyle.Render(strings.Join(recapMeta(it), " · "))}
	if st := m.briefs[it.Key]; st.pending {
		rows = append(rows, cursor+"  "+subtleStyle.Render("✶ summarizing…"))
	} else if it.Said != "" {
		rows = append(rows, cursor+"  "+it.Said)
	}
	return rows
}

func (m model) briefPage(width, height int) string {
	it, ok := m.currentRecap()
	switch {
	case m.recapLoading:
		return "\n " + mutedStyle.Render("Gathering every session's state…")
	case !ok:
		return ""
	}
	st := m.briefs[it.Key]
	lines := []string{"", " " + nameStyle.Render(withIcon(icons.kinds[it.Kind], it.Name)) + "  " + subtleStyle.Render(strings.Join(recapMeta(it), " · "))}
	if st.HasPlace {
		lines = append(lines, " "+subtleStyle.Render(recap.PlaceText(st.Place)))
	}
	lines = append(lines, "")
	switch {
	case !st.gathered:
		lines = append(lines, " "+mutedStyle.Render("Reading the session…"))
	case st.Summary != "":
		for _, s := range recap.Sections(st.Summary) {
			lines = append(lines, append(field(s[0], s[1], width), "")...)
		}
	default:
		if st.pending {
			lines = append(lines, " "+keyStyle.Render("✶ summarizing…"), "")
		}
		if st.err != nil {
			lines = append(lines, append(field("No brief", st.err.Error(), width), "")...)
		}
		lines = append(lines, field("First task", notify.Summary(st.Goal), width)...)
		lines = append(lines, field("You asked", it.Asked, width)...)
		lines = append(lines, field("It said", it.Said, width)...)
		lines = append(lines, "")
	}
	lines = append(lines, field("Changes", it.Changes, width)...)
	return strings.Join(lines[:min(len(lines), max(height, 1))], "\n")
}

func field(label, text string, width int) []string {
	if text == "" {
		return nil
	}
	body := strings.Split(ansi.Wordwrap(text, max(width-briefLabel-3, 20), ""), "\n")
	out := []string{" " + keyStyle.Render(fmt.Sprintf("%-*s", briefLabel, label)) + " " + body[0]}
	for _, l := range body[1:] {
		out = append(out, strings.Repeat(" ", briefLabel+2)+l)
	}
	return out
}
