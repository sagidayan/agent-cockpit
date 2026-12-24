package control

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/launch"
	"github.com/sagidayan/agent-cockpit/internal/paths"
	"github.com/sagidayan/agent-cockpit/internal/snapshot"
	"github.com/sagidayan/agent-cockpit/internal/state"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
)

const (
	startGrace = 8 * time.Second
	startPoll  = 200 * time.Millisecond
)

type started struct {
	pane  string
	entry snapshot.Entry
}

type restorer struct {
	session string
	live    []agents.Live
	started []started
	errs    []error
}

func Restore(entries []snapshot.Entry) ([]string, error) {
	session, err := Session()
	if err != nil {
		return nil, err
	}
	live, err := agents.List()
	if err != nil {
		return nil, err
	}
	r := &restorer{session: session, live: live}
	for _, e := range entries {
		r.resume(e, "")
	}
	r.dropFailed()
	var panes []string
	for _, s := range r.started {
		panes = append(panes, s.pane)
	}
	return panes, errors.Join(r.errs...)
}

func (r *restorer) resume(e snapshot.Entry, parent string) {
	pane := r.reattach(e, parent)
	if pane == "" {
		pane = r.start(e, parent)
	}
	for _, c := range e.Children {
		r.resume(c, pane)
	}
}

func (r *restorer) reattach(e snapshot.Entry, parent string) string {
	for _, a := range r.live {
		if snapshot.Matches(e, a) {
			setOption(a.ID, parentOption, parent)
			return a.ID
		}
	}
	return ""
}

func (r *restorer) start(e snapshot.Entry, parent string) string {
	if _, err := os.Stat(e.Dir); err != nil && !paths.IsChat(e.Dir) {
		r.fail(e, fmt.Errorf("%s no longer exists", paths.Contract(e.Dir)))
		return ""
	}
	pane, err := Spawn(r.session, Request{
		Kind: e.Kind, Dir: e.Dir, Name: cmp.Or(e.Name, filepath.Base(e.Dir)),
		ResumeID: e.SessionID, Label: e.Label, Mode: e.Mode, Parent: parent, Paused: e.Paused, Lead: e.Lead,
	})
	if pane != "" {
		r.started = append(r.started, started{pane, e})
	}
	if err != nil && (pane == "" || tmux.Running(pane)) {
		r.fail(e, err)
	}
	return pane
}

func (r *restorer) fail(e snapshot.Entry, err error) {
	r.errs = append(r.errs, fmt.Errorf("%s: %w", cmp.Or(e.Label, e.Name, filepath.Base(e.Dir)), err))
}

func (r *restorer) dropFailed() {
	waiting := slices.Clone(r.started)
	for deadline := time.Now().Add(startGrace); len(waiting) > 0 && time.Now().Before(deadline); time.Sleep(startPoll) {
		waiting = slices.DeleteFunc(waiting, func(s started) bool { return !tmux.Running(s.pane) || reported(s.pane) })
	}
	r.started = slices.DeleteFunc(r.started, func(s started) bool {
		if tmux.Running(s.pane) {
			return false
		}
		discard(s.pane)
		r.fail(s.entry, fmt.Errorf("closed right after starting, run `%s` in %s to see why", launch.Command(s.entry.Kind, s.entry.SessionID, false), paths.Contract(s.entry.Dir)))
		return true
	})
}

func reported(pane string) bool {
	a, err := state.Load(pane)
	return err == nil && a.Transcript != ""
}

func discard(pane string) {
	closeEditors(pane)
	_ = state.Remove(pane)
	_ = tmux.Kill(pane)
}
