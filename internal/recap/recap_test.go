package recap

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/projects"
	"github.com/sagidayan/agent-cockpit/internal/state"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
)

func TestBuild(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	agent := func(id, label, parent string, status state.Status, ago time.Duration) agents.Live {
		return agents.Live{
			Agent: state.Agent{Pane: id, Kind: "claude", Status: status, UpdatedAt: now.Add(-ago), Prompt: "do " + label, Message: label + " **done**"},
			Pane:  tmux.Pane{ID: id, Label: label, Parent: parent, Cwd: "/src/api"},
		}
	}
	live := []agents.Live{
		agent("%1", "lead", "", state.Idle, time.Hour),
		agent("%2", "tests", "%1", state.Done, 2*time.Hour),
		agent("%3", "docs", "%1", state.Done, 3*time.Hour),
		agent("%4", "build", "%1", state.Working, time.Minute),
		agent("%5", "auth", "", state.NeedsInput, 5*time.Minute),
		agent("%6", "older", "", state.Done, 5*time.Hour),
	}
	live[0].Pane.Lead = true
	live[3].Prompt = "[cockpit] child %9 is done"
	closed := []state.Closed{
		{Label: "fixed", Kind: "codex", Dir: "/src/web", Message: "merged", Diff: "1 files changed, +1 -0: a.go", ClosedAt: now.Add(-time.Hour)},
		{Name: "stale", Dir: "/src/web", ClosedAt: now.Add(-48 * time.Hour)},
	}
	diffs := map[string]string{"%2": "2 files changed, +5 -1: a.go, b.go", "%6": "1 files changed, +1 -1: c.go"}
	diff := func(a agents.Live) string { return diffs[a.ID] }
	projs := []projects.Project{{Name: "api", Dir: "/src/api"}}

	items := Build(live, closed, projs, now.Add(-24*time.Hour), diff)

	type row struct {
		section       Section
		name, project string
		parent, asked string
	}
	var got []row
	for _, it := range items {
		got = append(got, row{section: it.Section, name: it.Name, project: it.Project, parent: it.Parent, asked: it.Asked})
	}
	require.Equal(t, []row{
		{section: NeedsYou, name: "auth", project: "api", asked: "do auth"},
		{section: Review, name: "tests", project: "api", parent: "lead", asked: "do tests"},
		{section: Review, name: "older", project: "api", asked: "do older"},
		{section: Running, name: "build", project: "api", parent: "lead"},
		{section: Idle, name: "lead", project: "api", asked: "do lead"},
		{section: Idle, name: "docs", project: "api", parent: "lead", asked: "do docs"},
		{section: Closed, name: "fixed", project: "web"},
	}, got)
	require.Equal(t, "tests done", items[1].Said)
	require.True(t, items[4].Lead)
	require.Equal(t, "%2", items[1].Pane)
	require.Equal(t, "merged", items[6].Said)
}

func TestSince(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		seen time.Time
		want time.Time
	}{
		{name: "never opened", want: now.Add(-window)},
		{name: "opened an hour ago", seen: now.Add(-time.Hour), want: now.Add(-window)},
		{name: "opened before the weekend", seen: now.Add(-72 * time.Hour), want: now.Add(-72 * time.Hour)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, Since(tc.seen, now))
		})
	}
}

func TestBrief(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, in, want string
	}{
		{name: "empty", in: "", want: ""},
		{name: "few files", in: "2 files changed, +5 -1: a.go, b.go", want: "2 files changed, +5 -1: a.go, b.go"},
		{name: "many files", in: "5 files changed, +5 -1: a.go, b.go, c.go, d.go, e.go", want: "5 files changed, +5 -1: a.go, b.go, c.go and 2 more"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, brief(tc.in))
		})
	}
}

func TestAge(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "seconds", d: 42 * time.Second, want: "42s"},
		{name: "minutes", d: 5*time.Minute + 30*time.Second, want: "5m"},
		{name: "hours", d: 3*time.Hour + 59*time.Minute, want: "3h"},
		{name: "days", d: 50 * time.Hour, want: "2d"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, Age(tc.d))
		})
	}
}
