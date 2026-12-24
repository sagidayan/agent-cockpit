package tui

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/sagidayan/agent-cockpit/internal/control"
	"github.com/sagidayan/agent-cockpit/internal/snapshot"
)

type restoredMsg struct {
	n   int
	err error
}

func restore(entries []snapshot.Entry) tea.Cmd {
	return func() tea.Msg {
		panes, err := control.Restore(entries)
		return restoredMsg{len(panes), err}
	}
}

func (m model) restoreAll() (model, tea.Cmd) {
	if m.restoring {
		return m, nil
	}
	if len(m.restorable) == 0 {
		m.actionErr = errors.New("nothing to restore")
		return m, nil
	}
	if m.view == nil {
		m.actionErr = errors.New("run agc inside tmux to restore sessions")
		return m, nil
	}
	m.restoring, m.restoreErr = true, nil
	return m, restore(m.restorable)
}

func (m model) dismissRestore() model {
	if m.restoring {
		return m
	}
	m.actionErr = snapshot.Dismiss(m.restorable, m.all)
	m.restorable, m.restoreErr = nil, nil
	return m
}

func (m model) restoreBanner() string {
	n := snapshot.Count(m.restorable, m.all)
	switch {
	case m.restoring:
		return " " + keyStyle.Render(withIcon(icons.restore, "restoring sessions…"))
	case n == 0:
		return ""
	}
	return m.restoreErrView() + " " + keyStyle.Render(withIcon(icons.restore, fmt.Sprintf("%d session(s) not running", n))) + "  " +
		keyStyle.Render("R") + mutedStyle.Render(" restore  ") + keyStyle.Render("x") + mutedStyle.Render(" dismiss")
}

func (m model) restoreErrView() string {
	if m.restoreErr == nil {
		return ""
	}
	return errStyle.Render(ansi.Wordwrap(m.restoreErr.Error(), max(m.width-1, 20), "")) + "\n"
}

func restoredNotice(n int) string {
	if n == 1 {
		return "✓ restored 1 session"
	}
	return fmt.Sprintf("✓ restored %d sessions", n)
}

func cmdRestore(m model, _ string) (model, tea.Cmd) {
	return m.restoreAll()
}
