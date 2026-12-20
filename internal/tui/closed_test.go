package tui

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/state"
)

func TestResumeClosed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cases := []struct {
		name    string
		closed  state.Closed
		wantErr string
	}{
		{name: "no session", closed: state.Closed{Name: "w", Dir: dir}, wantErr: "w has no session to resume"},
		{name: "folder gone", closed: state.Closed{SessionID: "s1", Dir: dir + "/gone"}, wantErr: "no longer exists"},
		{name: "outside tmux", closed: state.Closed{SessionID: "s1", Dir: dir}, wantErr: "run agc inside tmux"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			next, cmd := model{overlay: "closed"}.resumeClosed(tc.closed)
			m := next.(model)
			require.Nil(t, cmd)
			require.Empty(t, m.overlay)
			require.ErrorContains(t, m.actionErr, tc.wantErr)
		})
	}
}
