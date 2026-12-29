package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sagidayan/agent-cockpit/internal/tmux"
)

const (
	viewerWidth = "70%"
	slotCommand = `printf '\n  agent-cockpit viewer slot\n'; exec tail -f /dev/null`
	pageCommand = `printf '\033[?25l'; cat %s; exec tail -f /dev/null`
)

type viewer struct {
	self     string
	slot     string
	viewing  string
	home     tmux.Pane
	borrowed string
	paging   bool
}

func newViewer() *viewer {
	self := os.Getenv("TMUX_PANE")
	if self == "" {
		return nil
	}
	tmux.Own(self)
	return &viewer{self: self}
}

func (v *viewer) show(p tmux.Pane) error {
	if v == nil || v.viewing == p.ID {
		return nil
	}
	if p.Session != tmux.Session {
		return v.hide()
	}
	if v.slot != "" && tmux.SwapIn(p.ID, v.slot, v.viewing) == nil {
		v.viewing, v.home = p.ID, p
		return nil
	}
	if err := v.restore(); err != nil {
		return err
	}
	if err := v.ensureSlot(); err != nil {
		return err
	}
	claim(p)
	if err := tmux.Swap(p.ID, v.slot); err != nil {
		return err
	}
	v.viewing, v.home = p.ID, p
	return nil
}

func (v *viewer) page(render func(width, height int) string) error {
	if v == nil {
		return nil
	}
	if err := v.restore(); err != nil {
		return err
	}
	if err := v.ensureSlot(); err != nil {
		return err
	}
	width, height, err := tmux.Size(v.slot)
	if err != nil {
		return err
	}
	path := filepath.Join(os.TempDir(), "agent-cockpit-page-"+strings.TrimPrefix(v.slot, "%")+".txt")
	if err := os.WriteFile(path, []byte(render(width, height)), 0o600); err != nil {
		return err
	}
	v.paging = true
	return tmux.Respawn(v.slot, os.TempDir(), fmt.Sprintf(pageCommand, "'"+path+"'"))
}

func (v *viewer) unpage() error {
	if v == nil || !v.paging {
		return nil
	}
	v.paging = false
	return tmux.Respawn(v.slot, os.TempDir(), slotCommand)
}

func (v *viewer) ensureSlot() error {
	if v.slot != "" && tmux.Exists(v.slot) {
		return nil
	}
	slot, err := tmux.SplitRight(v.self, viewerWidth, slotCommand)
	v.slot = slot
	tmux.Own(slot)
	return err
}

func (v *viewer) restore() error {
	if v == nil || v.viewing == "" {
		return nil
	}
	v.viewing = ""
	if err := tmux.Swap(v.slot, v.home.ID); err != nil {
		return v.reclaimSlot()
	}
	return nil
}

func (v *viewer) reclaimSlot() error {
	if err := tmux.JoinRight(v.slot, v.self, viewerWidth); err != nil {
		v.slot = ""
		return err
	}
	return nil
}

func (v *viewer) focus() error {
	if v == nil || v.viewing == "" {
		return nil
	}
	return tmux.Select(v.viewing)
}

func (v *viewer) goTo(p tmux.Pane) error {
	if err := v.restore(); err != nil {
		return err
	}
	claim(p)
	session, err := tmux.SessionOf(v.self)
	if err != nil {
		return err
	}
	window, err := tmux.WindowOf(p.ID)
	if err != nil {
		return err
	}
	target := session + ":" + window
	if v.borrowed != target {
		v.giveBack()
	}
	here, err := tmux.HasWindow(session, window)
	if err != nil {
		return err
	}
	if !here {
		if err := v.link(session, window); err != nil {
			return err
		}
		v.borrowed = target
	}
	return tmux.SelectWindow(target, p.ID)
}

func claim(p tmux.Pane) {
	if p.Session == tmux.Session {
		_ = tmux.SetPaneOption(p.ID, tmux.AgentOption, "1")
	}
}

func (v *viewer) link(session, window string) error {
	own, err := tmux.WindowOf(v.self)
	if err != nil {
		return err
	}
	return tmux.Link(window, session+":"+own)
}

func (v *viewer) giveBack() {
	if v == nil || v.borrowed == "" {
		return
	}
	_ = tmux.Unlink(v.borrowed)
	v.borrowed = ""
}

func (v *viewer) hide() error {
	if v == nil {
		return nil
	}
	err := v.restore()
	if v.slot != "" && tmux.Exists(v.slot) {
		err = errors.Join(err, tmux.Kill(v.slot))
	}
	v.slot, v.paging = "", false
	return err
}

func (v *viewer) close() {
	if v == nil {
		return
	}
	v.giveBack()
	_ = v.hide()
}
