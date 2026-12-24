package control

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/notify"
	"github.com/sagidayan/agent-cockpit/internal/state"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
)

const waiterOption = "@cockpit_waited_by"

var reports = map[state.Status]string{
	state.Done:       "is done%s. Read it with get_output / get_diff.",
	state.NeedsInput: "needs input%s. Read it with get_output and answer with send_task.",
}

func Waiting(pane, waiter string) func() {
	if waiter != "" {
		setOption(pane, waiterOption, fmt.Sprintf("%s %d", waiter, os.Getpid()))
	}
	return func() { _ = tmux.UnsetPaneOption(pane, waiterOption) }
}

func waitedBy(waiter, parent string) bool {
	pane, pid, ok := strings.Cut(waiter, " ")
	if pane != parent || !ok {
		return pane == parent
	}
	n, err := strconv.Atoi(pid)
	return err == nil && !errors.Is(syscall.Kill(n, 0), syscall.ESRCH)
}

func Report(prev, cur state.Agent) error {
	if prev.Status == cur.Status || cur.Paused || reports[cur.Status] == "" {
		return nil
	}
	cfg, err := config.Load()
	if err != nil || !cfg.Spawn.NotifyParent {
		return err
	}
	opts, err := tmux.PaneOptions(cur.Pane, parentOption, waiterOption, "@cockpit_label")
	if err != nil {
		return err
	}
	parent, waiter, label := opts[0], opts[1], opts[2]
	if parent == "" || waitedBy(waiter, parent) {
		return nil
	}
	if !tmux.Owned(parent) {
		return nil
	}
	p, err := state.Load(parent)
	if err != nil || p.Kind != "claude" || p.Status == state.NeedsInput {
		return nil
	}
	return tmux.SendText(parent, report(cur, label))
}

func report(a state.Agent, label string) string {
	who := cmp.Or(label, a.Pane)
	msg := strings.TrimRight(notify.Summary(a.Message), ".")
	if msg != "" {
		msg = ": " + msg
	}
	return fmt.Sprintf("[cockpit] child %s "+reports[a.Status], who, msg)
}
