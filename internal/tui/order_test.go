package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/snapshot"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
)

func live(ids ...string) []agents.Live {
	var list []agents.Live
	for _, id := range ids {
		parent, child, ok := strings.Cut(id, ">")
		if !ok {
			parent, child = "", id
		}
		list = append(list, agents.Live{Pane: tmux.Pane{ID: child, Parent: parent}, SessionID: "s" + child})
	}
	return list
}

func inDirs(list []agents.Live, dirs ...string) []agents.Live {
	for i := range list {
		list[i].Pane.Cwd = dirs[i]
	}
	return list
}

func ids(list []agents.Live) []string {
	var out []string
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

func TestArrange(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		order []string
		live  []agents.Live
		want  []string
	}{
		{"first load keeps the given order", nil, live("%2", "%1"), []string{"%2", "%1"}},
		{"new agents join at the bottom", []string{"%3", "%1"}, live("%1", "%2", "%3"), []string{"%3", "%1", "%2"}},
		{"closed agents drop out", []string{"%3", "%1", "%2"}, live("%1", "%2"), []string{"%1", "%2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, arrange(tc.order, tc.live))
		})
	}
}

func TestShift(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		all       []agents.Live
		favorites []snapshot.Entry
		sortBy    string
		grouped   bool
		selected  string
		step      int
		want      []string
		wantSaved bool
	}{
		{"down", live("%1", "%2", "%3"), nil, "", false, "%1", 1, []string{"%2", "%1", "%3"}, true},
		{"up", live("%1", "%2", "%3"), nil, "", false, "%3", -1, []string{"%1", "%3", "%2"}, true},
		{"top stays", live("%1", "%2"), nil, "", false, "%1", -1, []string{"%1", "%2"}, false},
		{"jumps over children", live("%1", "%1>%2", "%3"), nil, "", false, "%1", 1, []string{"%3", "%1", "%2"}, true},
		{"child stays with its parent", live("%1", "%1>%2", "%3"), nil, "", false, "%2", 1, []string{"%1", "%2", "%3"}, false},
		{"not past a favorite", live("%1", "%2"), []snapshot.Entry{{SessionID: "s%1"}}, "", false, "%2", -1, []string{"%1", "%2"}, false},
		{"not while sorted", live("%1", "%2"), nil, "name", false, "%1", 1, []string{"%1", "%2"}, false},
		{"within a project group", inDirs(live("%1", "%2", "%3"), "/a", "/b", "/a"), nil, "", true, "%1", 1, []string{"%3", "%1", "%2"}, true},
		{"not across project groups", inDirs(live("%1", "%2", "%3"), "/a", "/b", "/a"), nil, "", true, "%3", 1, []string{"%1", "%3", "%2"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := model{all: tc.all, favorites: tc.favorites, sortBy: tc.sortBy, grouped: tc.grouped, order: arrange(nil, tc.all), expanded: map[string]bool{"%1": true}}
			m = m.refreshView().selectID(tc.selected)
			m, cmd := m.shift(tc.step)
			require.Equal(t, tc.want, ids(m.agents))
			require.Equal(t, tc.wantSaved, cmd != nil)
			require.Equal(t, tc.selected, ids(m.agents)[m.cursor])
		})
	}
}

func press(m model, keys string) model {
	for _, k := range keys {
		next, _ := m.updateList(tea.KeyPressMsg{Code: k, Text: string(k)})
		m = next.(model)
	}
	return m
}

func TestRefreshWaitsForTheLastOne(t *testing.T) {
	t.Parallel()
	m, first := model{}.refresh()
	require.NotNil(t, first)
	m, second := m.refresh()
	require.Nil(t, second)
	next, _ := m.Update(agentsMsg{err: errors.New("no tmux")})
	_, third := next.(model).refresh()
	require.NotNil(t, third)
}

func TestListJumps(t *testing.T) {
	t.Parallel()
	cases := []struct {
		keys string
		from int
		want int
	}{
		{"G", 0, 2},
		{"gg", 2, 0},
		{"gj", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.keys, func(t *testing.T) {
			t.Parallel()
			m := model{all: live("%1", "%2", "%3"), expanded: map[string]bool{}}
			m = m.refreshView()
			m.cursor = tc.from
			m = press(m, tc.keys)
			require.Equal(t, tc.want, m.cursor)
			require.Empty(t, m.chord)
		})
	}
}

func TestTreeKeys(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name         string
		expanded     map[string]bool
		selected     string
		keys         string
		wantSelected string
		wantVisible  []string
	}{
		{"h collapses an open parent", map[string]bool{"%1": true, "%2": true}, "%2", "h", "%2", []string{"%1", "%2", "%4", "%5"}},
		{"h on a child goes to its parent", map[string]bool{"%1": true, "%2": true}, "%3", "h", "%2", []string{"%1", "%2", "%3", "%4", "%5"}},
		{"h twice walks up the tree", map[string]bool{"%1": true}, "%4", "hh", "%1", []string{"%1", "%5"}},
		{"E expands every parent", map[string]bool{}, "%1", "E", "%1", []string{"%1", "%2", "%3", "%4", "%5"}},
		{"E collapses when all are open and keeps the root selected", map[string]bool{"%1": true, "%2": true}, "%3", "E", "%1", []string{"%1", "%5"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := model{all: live("%1", "%1>%2", "%2>%3", "%1>%4", "%5"), expanded: tc.expanded}
			m = m.refreshView().selectID(tc.selected)
			m = press(m, tc.keys)
			require.Equal(t, tc.wantVisible, ids(m.agents))
			require.Equal(t, tc.wantSelected, ids(m.agents)[m.cursor])
		})
	}
}
