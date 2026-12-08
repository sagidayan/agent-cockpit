package mcpserver

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
)

func TestClosable(t *testing.T) {
	t.Parallel()
	agent := func(id, label, parent string) agents.Live {
		return agents.Live{Pane: tmux.Pane{ID: id, Label: label, Parent: parent}}
	}
	live := []agents.Live{agent("%1", "", ""), agent("%2", "api", "%1"), agent("%3", "", "%2"), agent("%4", "web", "%1"), agent("%5", "", "")}
	cases := []struct {
		name    string
		target  string
		caller  string
		want    []string
		wantErr string
	}{
		{name: "child without children", target: "%4", caller: "%1", want: []string{"%4"}},
		{name: "child by name", target: "web", caller: "%1", want: []string{"%4"}},
		{name: "child closes its own children first", target: "api", caller: "%1", want: []string{"%3", "%2"}},
		{name: "grandchild is not mine", target: "%3", caller: "%1", wantErr: "not your child"},
		{name: "unrelated agent", target: "%5", caller: "%1", wantErr: "not your child"},
		{name: "no caller pane", target: "api", wantErr: "api is not your child"},
		{name: "missing agent", target: "nope", caller: "%1", wantErr: `no agent matches "nope"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := closable(live, tc.target, tc.caller)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			var ids []string
			for _, a := range got {
				ids = append(ids, a.ID)
			}
			require.Equal(t, tc.want, ids)
		})
	}
}
