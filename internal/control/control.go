package control

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/changes"
	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/launch"
	"github.com/sagidayan/agent-cockpit/internal/paths"
	"github.com/sagidayan/agent-cockpit/internal/snapshot"
	"github.com/sagidayan/agent-cockpit/internal/state"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
	"github.com/sagidayan/agent-cockpit/internal/worktree"
)

const (
	editorOption = "@cockpit_editor_for"
	modeOption   = "@cockpit_mode"
	parentOption = "@cockpit_parent"
	leadOption   = "@cockpit_lead"
)

type Request struct {
	Kind, Dir, Name, Prompt, System, ResumeID, Label, Mode, Parent string
	Paused, Lead                                                   bool
}

const escapeGap = 150 * time.Millisecond

const resumeNote = "[cockpit] You were paused from the cockpit dashboard, not interrupted by the user. Continue where you left off."

func Session() (string, error) {
	return tmux.Session, tmux.EnsureSession()
}

func Spawn(session string, r Request) (string, error) {
	if paths.IsChat(r.Dir) {
		if err := os.MkdirAll(r.Dir, 0o755); err != nil {
			return "", err
		}
	}
	lead := r.Lead && r.Parent == ""
	command := launch.Command(r.Kind, r.ResumeID, lead)
	if r.ResumeID == "" {
		command = launch.Start(r.Kind, r.Prompt, r.System, lead)
	}
	if command == "" {
		return "", fmt.Errorf("unknown agent %q", r.Kind)
	}
	name := cmp.Or(r.Name, r.Label, filepath.Base(r.Dir))
	pane, err := tmux.NewWindow(session, name, r.Dir, command)
	if err != nil {
		return "", err
	}
	if r.Parent != "" {
		_ = tmux.Adopt(r.Parent)
	}
	if r.Label != "" {
		_ = tmux.SetLabel(pane, r.Label)
	}
	setOption(pane, tmux.AgentOption, "1")
	setOption(pane, modeOption, r.Mode)
	setOption(pane, parentOption, r.Parent)
	if lead {
		setOption(pane, leadOption, "1")
	}
	_ = state.Save(state.Agent{Pane: pane, Kind: r.Kind, Cwd: r.Dir, Status: state.Idle, SessionID: r.ResumeID, Paused: r.Paused})
	if r.Mode != "" && r.Mode != "code" && r.Mode != "hands-on" {
		return pane, nil
	}
	return pane, openEditor(pane, r.Dir)
}

func setOption(pane, name, value string) {
	if value != "" {
		_ = tmux.SetPaneOption(pane, name, value)
	}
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
	var panes []string
	var errs []error
	for _, e := range entries {
		pane, err := Resume(session, e, "", live)
		if pane != "" {
			panes = append(panes, pane)
		}
		errs = append(errs, err)
	}
	return panes, errors.Join(errs...)
}

func Resume(session string, e snapshot.Entry, parent string, live []agents.Live) (string, error) {
	pane, err := resumeOne(session, e, parent, live)
	if err != nil {
		return "", fmt.Errorf("%s: %w", cmp.Or(e.Label, e.Name, filepath.Base(e.Dir)), err)
	}
	var errs []error
	for _, c := range e.Children {
		_, err := Resume(session, c, pane, live)
		errs = append(errs, err)
	}
	return pane, errors.Join(errs...)
}

func resumeOne(session string, e snapshot.Entry, parent string, live []agents.Live) (string, error) {
	for _, a := range live {
		if snapshot.Matches(e, a) {
			setOption(a.ID, parentOption, parent)
			return a.ID, nil
		}
	}
	if _, err := os.Stat(e.Dir); err != nil && !paths.IsChat(e.Dir) {
		return "", fmt.Errorf("%s no longer exists", paths.Contract(e.Dir))
	}
	return Spawn(session, Request{
		Kind: e.Kind, Dir: e.Dir, Name: cmp.Or(e.Name, filepath.Base(e.Dir)),
		ResumeID: e.SessionID, Label: e.Label, Mode: e.Mode, Parent: parent, Paused: e.Paused, Lead: e.Lead,
	})
}

func openEditor(pane, dir string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	fields := strings.Fields(cfg.Editor.Command)
	if len(fields) == 0 {
		return nil
	}
	if _, err := exec.LookPath(fields[0]); err != nil {
		return nil
	}
	editor, err := tmux.SplitLeft(pane, cmp.Or(cfg.Editor.Width, "50%"), dir, cfg.Editor.Command)
	if err != nil {
		return err
	}
	return tmux.SetPaneOption(editor, editorOption, pane)
}

func Find(target string) (agents.Live, error) {
	live, err := agents.List()
	if err != nil {
		return agents.Live{}, err
	}
	return Match(live, target)
}

func Match(live []agents.Live, target string) (agents.Live, error) {
	for _, by := range []func(a agents.Live) bool{
		func(a agents.Live) bool { return a.ID == target },
		func(a agents.Live) bool { return strings.EqualFold(a.Label, target) },
		func(a agents.Live) bool { return strings.EqualFold(a.WindowName, target) },
	} {
		var found []agents.Live
		for _, a := range live {
			if by(a) {
				found = append(found, a)
			}
		}
		switch len(found) {
		case 1:
			return found[0], nil
		case 0:
			continue
		default:
			return agents.Live{}, fmt.Errorf("%q matches %d agents, use a pane id", target, len(found))
		}
	}
	return agents.Live{}, fmt.Errorf("no agent matches %q", target)
}

func UniqueLabel(live []agents.Live, base string) string {
	base = strings.Join(strings.Fields(base), "-")
	taken := func(name string) bool {
		return slices.ContainsFunc(live, func(a agents.Live) bool { return strings.EqualFold(a.Label, name) })
	}
	name := base
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return name
}

func Send(a agents.Live, text string) error {
	if err := tmux.SendText(a.ID, text); err != nil {
		return err
	}
	_, _, _, err := state.Update(a.ID, func(p state.Agent) (state.Agent, bool) {
		if p.Pane == "" {
			p = a.Agent
		}
		p.Status, p.Prompt, p.Message, p.Paused = state.Working, text, "", false
		return p, true
	})
	return err
}

func Stop(a agents.Live) error {
	for i := range escapes(a.Kind) {
		if i > 0 {
			time.Sleep(escapeGap)
		}
		if err := tmux.SendKeys(a.ID, "Escape"); err != nil {
			return err
		}
	}
	return nil
}

func escapes(kind string) int {
	if kind == "opencode" {
		return 2
	}
	return 1
}

func Pause(a agents.Live) error {
	if err := markPaused(a.ID, true); err != nil {
		return err
	}
	if err := Stop(a); err != nil {
		return errors.Join(err, markPaused(a.ID, false))
	}
	return nil
}

func markPaused(pane string, paused bool) error {
	_, _, _, err := state.Update(pane, func(p state.Agent) (state.Agent, bool) {
		if p.Pane == "" {
			return p, false
		}
		p.Paused = paused
		return p, true
	})
	return err
}

func Continue(a agents.Live) error {
	return Send(a, resumeNote)
}

func Kill(a agents.Live) (string, error) {
	if !tmux.Owned(a.ID) {
		return "", fmt.Errorf("%s is in your %q tmux session; cockpit only closes its own agents", a.ID, a.Session)
	}
	handOver(a)
	_ = state.AddClosed(record(a))
	editors, _ := tmux.PanesWithOption(editorOption, a.ID)
	for _, e := range editors {
		_ = tmux.Kill(e)
	}
	_ = state.Remove(a.ID)
	if err := tmux.Kill(a.ID); err != nil {
		return "", err
	}
	_ = snapshot.Forget(a)
	if paths.IsChat(a.Pane.Cwd) {
		return "", os.RemoveAll(a.Pane.Cwd)
	}
	w, ok := worktree.Of(a.Pane.Cwd)
	if !ok {
		return "", nil
	}
	live, err := agents.List()
	if err != nil {
		return "", err
	}
	if inUse(w, live) {
		return "kept worktree " + paths.Contract(w.Path) + ", another agent is using it", nil
	}
	return clean(w)
}

func inUse(w worktree.Worktree, live []agents.Live) bool {
	return slices.ContainsFunc(live, func(a agents.Live) bool { return worktree.Within(a.Pane.Cwd, w.Path) })
}

func clean(w worktree.Worktree) (string, error) {
	kept, err := worktree.Remove(w)
	switch {
	case err != nil:
		return "", err
	case kept != "":
		return fmt.Sprintf("kept worktree %s and branch %s: %s", paths.Contract(w.Path), w.Branch, kept), nil
	}
	return fmt.Sprintf("removed worktree %s and branch %s", paths.Contract(w.Path), w.Branch), nil
}

func CleanWorktrees(dirs []string, live []agents.Live) (removed int, kept []string) {
	seen := map[string]bool{}
	for _, dir := range dirs {
		all, _ := worktree.List(dir)
		for _, w := range all {
			if seen[w.Path] || inUse(w, live) {
				continue
			}
			seen[w.Path] = true
			msg, err := worktree.Remove(w)
			if err == nil && msg == "" {
				removed++
				continue
			}
			kept = append(kept, fmt.Sprintf("%s (%s)", paths.Contract(w.Path), cmp.Or(msg, fmt.Sprint(err))))
		}
	}
	return removed, kept
}

func Restart(a agents.Live) error {
	if a.SessionID == "" {
		return fmt.Errorf("no session recorded for this %s agent, cannot resume it", a.Kind)
	}
	command := launch.Command(a.Kind, a.SessionID, a.Pane.Lead)
	if command == "" {
		return fmt.Errorf("unknown agent %q", a.Kind)
	}
	if err := markRestarting(a, true); err != nil {
		return err
	}
	if err := tmux.Respawn(a.ID, a.Pane.Cwd, command); err != nil {
		return errors.Join(err, markRestarting(a, false))
	}
	return nil
}

func markRestarting(a agents.Live, on bool) error {
	_, _, _, err := state.Update(a.ID, func(p state.Agent) (state.Agent, bool) {
		if p.Pane == "" {
			p = a.Agent
		}
		p.Restarting = on
		if on {
			p.Status, p.Message, p.Prompt = state.Idle, "", ""
		}
		return p, true
	})
	return err
}

func record(a agents.Live) state.Closed {
	return state.Closed{
		Name: a.WindowName, Label: a.Label, Kind: a.Kind, Dir: a.Pane.Cwd, Mode: a.Mode,
		Parent: parentName(a.Parent), SessionID: a.SessionID, Message: a.Message,
		Diff: diffSummary(a), CostUSD: agents.Spent(a), Lead: a.Pane.Lead, ClosedAt: time.Now(),
	}
}

func parentName(pane string) string {
	if pane == "" {
		return ""
	}
	label, window, _ := tmux.Names(pane)
	return cmp.Or(label, window)
}

func diffSummary(a agents.Live) string {
	diff := changes.Diff(a, []agents.Live{a})
	if diff == "" {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(changes.Summary(diff), "# "))
}

func handOver(a agents.Live) {
	if a.Parent == "" {
		return
	}
	if saved, err := state.Load(a.ID); err == nil {
		a.Touched, a.ClosedCost = saved.Touched, saved.ClosedCost
	}
	touched, spent := changes.Touched(a), agents.Spent(a)
	if len(touched) == 0 && spent == 0 {
		return
	}
	_, _, _, _ = state.Update(a.Parent, func(p state.Agent) (state.Agent, bool) {
		if p.Pane == "" {
			return p, false
		}
		p.Touched = slices.Compact(slices.Sorted(slices.Values(append(p.Touched, touched...))))
		p.ClosedCost += spent
		return p, true
	})
}

func Move(a agents.Live) (bool, error) {
	session, err := Session()
	if err != nil {
		return false, err
	}
	window, err := tmux.WindowOf(a.ID)
	if err != nil {
		return false, err
	}
	if here, err := tmux.HasWindow(session, window); err != nil || here {
		return false, err
	}
	if err := tmux.Adopt(a.ID); err != nil {
		return false, err
	}
	n, err := tmux.PaneCount(a.ID)
	switch {
	case err != nil:
		return false, err
	case n > 1:
		return true, tmux.BreakPane(a.ID, session, a.WindowName)
	}
	return true, tmux.MoveWindow(window, session)
}

func SetLabel(a agents.Live, label string) error {
	return tmux.SetLabel(a.ID, strings.Join(strings.Fields(label), " "))
}
