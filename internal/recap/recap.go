package recap

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/changes"
	"github.com/sagidayan/agent-cockpit/internal/notify"
	"github.com/sagidayan/agent-cockpit/internal/projects"
	"github.com/sagidayan/agent-cockpit/internal/state"
	"github.com/sagidayan/agent-cockpit/internal/transcript"
	"github.com/sagidayan/agent-cockpit/internal/worktree"
)

type Section int

const (
	NeedsYou Section = iota
	Review
	Running
	Idle
	Closed
)

var Titles = map[Section]string{
	NeedsYou: "needs you",
	Review:   "ready to review",
	Running:  "still running",
	Idle:     "idle",
	Closed:   "closed lately",
}

const (
	window     = 24 * time.Hour
	briefFiles = 3
)

type Item struct {
	Section    Section
	Key        string
	Name       string
	Pane       string
	Dir        string
	Transcript string
	Kind       string
	Project    string
	Parent     string
	Lead       bool
	Status     state.Status
	Asked      string
	Said       string
	Changes    string
	When       time.Time
	Closed     state.Closed
}

func OwnChanges(a agents.Live) string {
	diff := changes.Diff(a, []agents.Live{a})
	if diff == "" {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(changes.Summary(diff), "# "))
}

func Since(seen, now time.Time) time.Time {
	if seen.IsZero() || seen.After(now.Add(-window)) {
		return now.Add(-window)
	}
	return seen
}

func Build(live []agents.Live, closed []state.Closed, projs []projects.Project, since time.Time, diff func(agents.Live) string) []Item {
	names := make(map[string]string, len(live))
	for _, a := range live {
		names[a.ID] = a.Name()
	}
	var items []Item
	for _, a := range live {
		it := Item{
			Key: cmp.Or(a.SessionID, a.ID), Name: a.Name(), Pane: a.ID, Dir: a.Pane.Cwd, Transcript: claudeTranscript(a.Agent),
			Kind: a.Kind, Project: project(projs, a.Pane.Cwd),
			Parent: cmp.Or(names[a.Parent], a.Parent), Lead: a.Pane.Lead, Status: a.Status,
			Asked: asked(a.Prompt), Said: notify.Summary(a.Message), Changes: brief(diff(a)), When: a.UpdatedAt,
		}
		it.Section = section(a, it.Changes)
		items = append(items, it)
	}
	for _, c := range closed {
		if c.ClosedAt.Before(since) {
			continue
		}
		items = append(items, Item{
			Section: Closed, Key: cmp.Or(c.SessionID, c.Dir+"@"+c.ClosedAt.Format(time.RFC3339)), Name: cmp.Or(c.Label, c.Name, filepath.Base(c.Dir)),
			Dir: c.Dir, Transcript: claudeTranscript(state.Agent{Kind: c.Kind, Cwd: c.Dir, SessionID: c.SessionID}), Kind: c.Kind,
			Project: project(projs, c.Dir), Parent: c.Parent, Lead: c.Lead,
			Said: notify.Summary(c.Message), Changes: brief(c.Diff), When: c.ClosedAt, Closed: c,
		})
	}
	slices.SortStableFunc(items, func(a, b Item) int {
		return cmp.Or(cmp.Compare(a.Section, b.Section), b.When.Compare(a.When))
	})
	return items
}

func claudeTranscript(a state.Agent) string {
	if a.Kind != "claude" {
		return ""
	}
	return transcript.File(a)
}

func asked(prompt string) string {
	if strings.HasPrefix(prompt, "[cockpit]") {
		return ""
	}
	return notify.Summary(prompt)
}

func brief(changes string) string {
	head, files, ok := strings.Cut(changes, ": ")
	if !ok {
		return changes
	}
	list := strings.Split(files, ", ")
	if len(list) <= briefFiles {
		return changes
	}
	return head + ": " + strings.Join(list[:briefFiles], ", ") + fmt.Sprintf(" and %d more", len(list)-briefFiles)
}

func section(a agents.Live, changes string) Section {
	switch {
	case a.Status == state.NeedsInput || a.OverBudget || a.MCP == agents.MCPDown || a.MCP == agents.MCPBlocked:
		return NeedsYou
	case a.Status == state.Working || a.Status == state.Background:
		return Running
	case changes != "":
		return Review
	}
	return Idle
}

func project(projs []projects.Project, dir string) string {
	if p, ok := projects.ForDir(projs, worktree.Origin(dir)); ok {
		return p.Name
	}
	return filepath.Base(dir)
}

func Load(now time.Time) ([]Item, error) {
	live, err := agents.List()
	if err != nil {
		return nil, err
	}
	projs, err := projects.Load()
	if err != nil {
		return nil, err
	}
	since := Since(state.LoadRecapSeen(), now)
	return Build(live, state.LoadClosed(), projs, since, OwnChanges), state.SaveRecapSeen(now)
}

func Age(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}
