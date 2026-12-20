package cli

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/gitdiff"
	"github.com/sagidayan/agent-cockpit/internal/recap"
	"github.com/sagidayan/agent-cockpit/internal/state"
)

func TestPrintRecap(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	auth := recap.Item{Section: recap.NeedsYou, Name: "auth", Project: "api", Kind: "claude", Lead: true, Status: state.NeedsInput, Asked: "fix login", Said: "which user?", When: now.Add(-5 * time.Minute)}
	docs := recap.Item{Section: recap.Closed, Name: "docs", Project: "web", Kind: "codex", Parent: "auth", Changes: "1 files changed, +2 -0: README.md", When: now.Add(-2 * time.Hour)}
	cases := []struct {
		name   string
		items  []recap.Item
		briefs []briefed
		want   string
	}{
		{name: "nothing", want: "Nothing to recap: no agents running and nothing closed lately.\n"},
		{name: "no briefs", items: []recap.Item{auth, docs}, briefs: make([]briefed, 2), want: `NEEDS YOU
  auth  api · claude · lead · needs input · updated 5m ago
    asked       fix login
    said        which user?

CLOSED LATELY
  docs  web · codex · child of auth · closed 2h ago
    diff        1 files changed, +2 -0: README.md
`},
		{name: "brief", items: []recap.Item{auth}, briefs: []briefed{{Briefing: recap.Briefing{
			HasPlace: true, Place: gitdiff.Place{Branch: "fix-login", Base: "origin/main", Ahead: 2, Uncommitted: 1},
			Summary: "Goal: Fix the login.\nDone: Found the race.\nWhere it is: Waiting for you.\nNext: Pick a user.",
		}}}, want: `NEEDS YOU
  auth  api · claude · lead · needs input · updated 5m ago
    git         branch fix-login, 2 commits ahead of origin/main, 1 uncommitted file
    goal        Fix the login.
    done        Found the race.
    where it is Waiting for you.
    next        Pick a user.
`},
		{name: "brief failed", items: []recap.Item{auth}, briefs: []briefed{{err: errors.New("claude -p: not logged in")}}, want: `NEEDS YOU
  auth  api · claude · lead · needs input · updated 5m ago
    asked       fix login
    said        which user?
    no brief    claude -p: not logged in
`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var b strings.Builder
			printRecap(&b, tc.items, tc.briefs, now)
			require.Equal(t, tc.want, b.String())
		})
	}
}
