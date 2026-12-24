package agents

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/mcpconfig"
)

func TestDownState(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		status   mcpconfig.Status
		fallback bool
		want     MCPState
	}{
		{name: "server died", status: mcpconfig.Direct, want: MCPDown},
		{name: "server died with the fallback on", status: mcpconfig.Direct, fallback: true, want: MCPDown},
		{name: "not registered", status: mcpconfig.Missing, want: MCPDown},
		{name: "a gateway runs the server elsewhere", status: mcpconfig.Gateway, want: MCPUp},
		{name: "blocked", status: mcpconfig.Blocked, want: MCPBlocked},
		{name: "blocked with the fallback on", status: mcpconfig.Blocked, fallback: true, want: MCPOnCLI},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, downState(tc.status, tc.fallback))
		})
	}
}

func TestElapsed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in   string
		want time.Duration
	}{
		{in: "00:05", want: 5 * time.Second},
		{in: "12:34", want: 12*time.Minute + 34*time.Second},
		{in: "01:00:00", want: time.Hour},
		{in: "2-03:04:05", want: 2*24*time.Hour + 3*time.Hour + 4*time.Minute + 5*time.Second},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, elapsed(tc.in), tc.in)
	}
}

func TestMCPDown(t *testing.T) {
	t.Parallel()
	procs := parseProcesses(`
  100     1   10:00 -zsh
  101   100   09:59 claude
  102   101   09:58 /Users/me/bin/cockpit mcp
  200     1   10:00 -zsh
  201   200   09:59 claude --resume abc
  300     1   00:10 claude
  400     1   10:00 opencode --standalone
  401   400   09:59 /opt/homebrew/bin/opencode serve --stdio
  402   401   09:58 /Users/me/bin/cockpit mcp
  500     1   10:00 -zsh
  600     1   10:00 codex
  700     1   10:00 claude
  701   700   09:59 /opt/claude daemon run --origin transient
  702   701   09:58 claude bg-pty-host --bg-pty-host /tmp/x.sock
  703   702   09:58 claude bg-spare --bg-spare /tmp/y.sock
  704   703   09:57 /Users/me/bin/cockpit mcp
  800     1   10:00 opencode
  900     1   10:00 /usr/local/bin/node /usr/local/bin/claude
  901   900   09:59 /Users/me/bin/cockpit mcp
  950     1   10:00 node /Users/me/.npm-global/bin/claude --resume abc
 1000     1   10:00 claude
 1001  1000   09:59 /usr/local/bin/agent-cockpit mcp
 1100     1   10:00 opencode
 1101  1100   09:59 opencode serve --stdio
 1102  1101   09:58 /home/me/.local/bin/agc mcp
 1200     1   10:00 claude
 1201  1200   00:05 agc recap
`)
	cases := []struct {
		name string
		kind string
		pid  string
		want bool
	}{
		{name: "claude with its server", kind: "claude", pid: "100", want: false},
		{name: "claude without a server", kind: "claude", pid: "200", want: true},
		{name: "claude still starting", kind: "claude", pid: "300", want: false},
		{name: "opencode server as a grandchild", kind: "opencode", pid: "400", want: false},
		{name: "agent exited to the shell", kind: "claude", pid: "500", want: false},
		{name: "unchecked kind", kind: "codex", pid: "600", want: false},
		{name: "only a spare session of the claude daemon has a server", kind: "claude", pid: "700", want: true},
		{name: "opencode without a server", kind: "opencode", pid: "800", want: true},
		{name: "npm claude with its server", kind: "claude", pid: "900", want: false},
		{name: "npm claude without a server", kind: "claude", pid: "950", want: true},
		{name: "claude with an agent-cockpit server", kind: "claude", pid: "1000", want: false},
		{name: "opencode with an agc server", kind: "opencode", pid: "1100", want: false},
		{name: "agc running another command is not a server", kind: "claude", pid: "1200", want: true},
		{name: "unknown pane pid", kind: "claude", pid: "", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, mcpDown(tc.kind, tc.pid, procs))
		})
	}
}
