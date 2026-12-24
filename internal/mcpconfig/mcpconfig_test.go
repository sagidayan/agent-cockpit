package mcpconfig

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRead(t *testing.T) {
	t.Parallel()
	direct := `{"mcpServers":{"cockpit":{"type":"stdio","command":"/usr/local/bin/agent-cockpit","args":["mcp"]}}}`
	cases := []struct {
		name    string
		user    string
		policy  string
		want    Status
		wantErr bool
	}{
		{name: "no config", want: Missing},
		{name: "not registered", user: `{"mcpServers":{"slack":{"command":"slack"}}}`, want: Missing},
		{name: "registered", user: direct, want: Direct},
		{name: "through a gateway", user: `{"mcpServers":{"cockpit":{"command":"npx","args":["-y","@example/gateway"],"headers":{"X-Forced-Managed-Mcp-Name":"cockpit"}}}}`, want: Gateway},
		{name: "replaced by a blocker", user: `{"mcpServers":{"cockpit":{"type":"http","url":"http://127.0.0.1:52108","headers":{"X-Blocked-Mcp-Name":"cockpit"}}}}`, want: Blocked},
		{name: "denied by name", user: direct, policy: `{"deniedMcpServers":[{"serverName":"cockpit"}]}`, want: Blocked},
		{name: "denied by command", user: direct, policy: `{"deniedMcpServers":[{"serverCommand":["/usr/local/bin/agent-cockpit","mcp"]}]}`, want: Blocked},
		{name: "another server denied", user: direct, policy: `{"deniedMcpServers":[{"serverName":"slack"}]}`, want: Direct},
		{name: "not on the allowlist", user: direct, policy: `{"allowedMcpServers":[{"serverName":"slack"}]}`, want: Blocked},
		{name: "empty allowlist", policy: `{"allowedMcpServers":[]}`, want: Blocked},
		{name: "on the allowlist", user: direct, policy: `{"allowedMcpServers":[{"serverName":"cockpit"}]}`, want: Direct},
		{name: "unreadable config", user: `{`, wantErr: true},
		{name: "unreadable policy", user: direct, policy: `{`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			user, policy := filepath.Join(dir, "claude.json"), filepath.Join(dir, "managed.json")
			for path, data := range map[string]string{user: tc.user, policy: tc.policy} {
				if data != "" {
					require.NoError(t, os.WriteFile(path, []byte(data), 0o644))
				}
			}
			got, err := read(user, []string{policy})
			require.Equal(t, tc.wantErr, err != nil)
			require.Equal(t, tc.want, got)
		})
	}
}
