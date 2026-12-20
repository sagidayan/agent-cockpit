package tui

import (
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/gitdiff"
	"github.com/sagidayan/agent-cockpit/internal/recap"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
	"github.com/sagidayan/agent-cockpit/internal/transcript"
)

func TestUpdateRecap(t *testing.T) {
	t.Parallel()
	items := []recap.Item{
		{Section: recap.NeedsYou, Name: "auth", Pane: "%1"},
		{Section: recap.Review, Name: "tests", Pane: "%2"},
	}
	down := tea.KeyPressMsg{Code: 'j', Text: "j"}
	live := []agents.Live{{Pane: tmux.Pane{ID: "%1"}}, {Pane: tmux.Pane{ID: "%2"}}}
	cases := []struct {
		name        string
		keys        []tea.KeyPressMsg
		wantOverlay string
		wantCursor  int
		wantAgent   string
	}{
		{name: "down moves", keys: []tea.KeyPressMsg{down}, wantOverlay: "recap", wantCursor: 1},
		{name: "down stops at the end", keys: []tea.KeyPressMsg{down, down, down}, wantOverlay: "recap", wantCursor: 1},
		{name: "up stops at the top", keys: []tea.KeyPressMsg{{Code: 'k', Text: "k"}}, wantOverlay: "recap"},
		{name: "enter jumps to the agent", keys: []tea.KeyPressMsg{down, {Code: tea.KeyEnter}}, wantCursor: 1, wantAgent: "%2"},
		{name: "esc closes", keys: []tea.KeyPressMsg{{Code: tea.KeyEscape}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := model{overlay: "recap", recap: items, agents: live}
			for _, k := range tc.keys {
				next, _ := m.updateRecap(k)
				m = next.(model)
			}
			require.Equal(t, tc.wantOverlay, m.overlay)
			require.Equal(t, tc.wantCursor, m.recapCursor)
			if tc.wantAgent != "" {
				a, ok := m.selected()
				require.True(t, ok)
				require.Equal(t, tc.wantAgent, a.ID)
			}
		})
	}
}

func TestRecapKeyOpensIt(t *testing.T) {
	t.Parallel()
	next, cmd := model{}.updateList(tea.KeyPressMsg{Code: 'w', Text: "w"})
	m := next.(model)
	require.Equal(t, "recap", m.overlay)
	require.True(t, m.recapLoading)
	require.NotNil(t, cmd)
}

func TestRecapView(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		m    model
		want []string
	}{
		{name: "loading", m: model{recapLoading: true}, want: []string{"Gathering"}},
		{name: "empty", m: model{}, want: []string{"Nothing to recap"}},
		{name: "sections", m: model{recap: []recap.Item{
			{Section: recap.NeedsYou, Name: "auth", Project: "api", Asked: "fix login", Said: "which user?"},
			{Section: recap.Closed, Name: "docs", Project: "web", Changes: "1 files changed, +2 -0: README.md"},
		}}, want: []string{"NEEDS YOU", "auth", "which user?", "CLOSED LATELY", "docs"}},
		{name: "summarizing", m: model{recap: []recap.Item{{Key: "k", Name: "auth", Said: "which user?"}}, briefs: map[string]briefState{"k": {pending: true}}}, want: []string{"auth", "summarizing"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.m.width = 120
			out := tc.m.recapView(40)
			for _, w := range tc.want {
				require.Contains(t, out, w)
			}
		})
	}
}

func TestBriefPage(t *testing.T) {
	t.Parallel()
	item := recap.Item{Key: "k", Name: "auth", Project: "api", Asked: "fix login", Said: "which user?", Changes: "1 files changed, +2 -0: a.go"}
	place := gitdiff.Place{Branch: "fix", Base: "origin/main", Ahead: 2}
	cases := []struct {
		name    string
		m       model
		want    []string
		wantNot []string
	}{
		{name: "loading", m: model{recapLoading: true}, want: []string{"Gathering"}},
		{name: "reading", m: model{recap: []recap.Item{item}}, want: []string{"auth", "Reading the session"}},
		{name: "summary", m: model{recap: []recap.Item{item}, briefs: map[string]briefState{"k": {gathered: true, Briefing: recap.Briefing{
			HasPlace: true, Place: place, Summary: "Goal: Fix the login race.\nNext: Pick a user.",
		}}}}, want: []string{"branch fix, 2 commits ahead of origin/main", "Goal", "Fix the login race.", "Next", "Pick a user.", "Changes"}, wantNot: []string{"which user?"}},
		{name: "summarizing shows the facts", m: model{recap: []recap.Item{item}, briefs: map[string]briefState{"k": {gathered: true, pending: true, Briefing: recap.Briefing{Goal: "fix the login"}}}},
			want: []string{"summarizing", "First task", "fix the login", "You asked", "It said", "which user?"}},
		{name: "failed", m: model{recap: []recap.Item{item}, briefs: map[string]briefState{"k": {gathered: true, err: errors.New("claude -p: not logged in")}}},
			want: []string{"No brief", "not logged in", "which user?"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out := tc.m.briefPage(100, 40)
			for _, w := range tc.want {
				require.Contains(t, out, w)
			}
			for _, w := range tc.wantNot {
				require.NotContains(t, out, w)
			}
		})
	}
}

func TestSetBrief(t *testing.T) {
	t.Parallel()
	items := []recap.Item{{Key: "k", Name: "auth"}}
	material := recap.Briefing{Goal: "x", Recent: []transcript.Message{{Role: transcript.User, Text: "go"}}}
	cases := []struct {
		name        string
		cfg         config.Recap
		msg         briefMsg
		wantPending bool
		wantCmd     bool
		wantStored  bool
	}{
		{name: "gathered starts a summary", cfg: config.Recap{Summarize: true}, msg: briefMsg{key: "k", brief: material}, wantPending: true, wantCmd: true, wantStored: true},
		{name: "summaries off", msg: briefMsg{key: "k", brief: material}, wantStored: true},
		{name: "cached summary", cfg: config.Recap{Summarize: true}, msg: briefMsg{key: "k", brief: recap.Briefing{Summary: "Goal: x", Recent: material.Recent}}, wantStored: true},
		{name: "nothing to summarize", cfg: config.Recap{Summarize: true}, msg: briefMsg{key: "k"}, wantStored: true},
		{name: "summary arrived", cfg: config.Recap{Summarize: true}, msg: briefMsg{key: "k", brief: material, summarized: true, err: errors.New("x")}, wantStored: true},
		{name: "stale key", cfg: config.Recap{Summarize: true}, msg: briefMsg{key: "gone", brief: material}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := model{overlay: "recap", recap: items, recapCfg: tc.cfg, briefs: map[string]briefState{}}
			m, cmd := m.setBrief(tc.msg)
			st, ok := m.briefs[tc.msg.key]
			require.Equal(t, tc.wantStored, ok)
			require.Equal(t, tc.wantPending, st.pending)
			require.Equal(t, tc.wantCmd, cmd != nil)
			require.Equal(t, tc.msg.err, st.err)
		})
	}
}
