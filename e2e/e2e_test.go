//go:build e2e

package e2e

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/snapshot"
)

func TestGuard(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		session string
		args    []string
		wantErr bool
	}{
		{"send to a user pane", "0", []string{"send", "hello"}, true},
		{"kill a user pane", "0", []string{"kill"}, true},
		{"label a user pane", "0", []string{"label", "mine"}, true},
		{"send to its own pane", "cockpit", []string{"send", "hello"}, false},
		{"kill its own pane", "cockpit", []string{"kill"}, false},
		{"label its own pane", "cockpit", []string{"label", "mine"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			pane := e.agent(tc.session)
			args := append([]string{tc.args[0], pane}, tc.args[1:]...)
			out, err := e.cockpit(args...)
			if tc.wantErr {
				require.Error(t, err)
				require.Contains(t, out, `is in your "0" tmux session`)
				require.Equal(t, "0", e.format(pane, "#{session_name}"))
				require.Empty(t, e.format(pane, "#{@cockpit_label}"))
				return
			}
			require.NoError(t, err, out)
		})
	}
}

func TestMoveHandsOverOnlyTheAgentPane(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	agent := e.agent("0")
	other := e.tmux("split-window", "-d", "-P", "-F", "#{pane_id}", "-t", agent, "sleep 100000")
	d := e.dashboard()
	e.showing(d, "claude")
	e.keys(d, "m")
	e.eventually(func() bool { return e.format(agent, "#{session_name}") != "0" })
	require.Equal(t, "1", e.format(agent, "#{@cockpit_agent}"))
	require.Equal(t, "0", e.format(other, "#{session_name}"))
	require.Equal(t, []string{other}, e.panes(other))
}

func TestViewerRestoresOnQuit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	agent := e.agent("cockpit")
	window := e.format(agent, "#{window_id}")
	d := e.dashboard()
	e.viewing(d, agent)
	e.keys(d, "q")
	e.eventually(func() bool { return e.format(d, "#{pane_dead}") == "1" })
	require.Equal(t, window, e.format(agent, "#{window_id}"))
	require.Equal(t, []string{d}, e.panes(d))
}

func TestExpandedParentsSurviveARestart(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	parent, child := e.agent("cockpit"), e.agent("cockpit")
	e.tmux("set-option", "-p", "-t", child, "@cockpit_parent", parent)
	first := e.dashboard()
	e.showing(first, "▸")
	e.keys(first, "E")
	e.showing(first, "▾")
	e.keys(first, "q")
	e.eventually(func() bool { return e.format(first, "#{pane_dead}") == "1" })
	e.showing(e.dashboard(), "▾")
}

func TestRestoreReportsWhatDidNotComeBack(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.tmux("set-environment", "-g", "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	parent := e.agent("cockpit")
	e.hook(parent, "SessionStart", "session_id", "parent")
	entry := func(id string, children ...snapshot.Entry) snapshot.Entry {
		return snapshot.Entry{Kind: "claude", Dir: e.dir, Name: "w-" + id, SessionID: id, Children: children}
	}
	e.saveSnapshot(entry("parent", entry("child")), entry("broken"), entry(""))

	out, err := e.cockpit("restore")
	require.Error(t, err)
	require.Contains(t, out, "restored 1 of 2")
	require.Contains(t, out, "w-broken: closed right after starting, run `claude --resume 'broken'`")
	child, _, _ := strings.Cut(out, "\n")
	require.Equal(t, parent, e.format(child, "#{@cockpit_parent}"))
	require.NotContains(t, e.tmux("list-windows", "-t", "=cockpit", "-F", "#{window_name}"), "w-broken")

	out, err = e.cockpit("restore")
	require.Error(t, err)
	require.Contains(t, out, "restored 0 of 1")
}

func TestStoppedAgentIsOfferedWhileTheDashboardRuns(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		session string
		back    bool
	}{
		{name: "comes back", session: "fine", back: true},
		{name: "says why it did not", session: "broken"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			kept, stopped := e.agent("cockpit"), e.agent("cockpit")
			e.hook(kept, "SessionStart", "session_id", "kept")
			e.hook(stopped, "SessionStart", "session_id", tc.session)
			d := e.dashboard()
			e.viewing(d, kept)
			e.showing(d, "2 agents")
			require.NotContains(t, e.capture(d), "not running")
			e.tmux("kill-pane", "-t", stopped)
			e.showing(d, "1 session(s) not running")
			e.keys(d, "R")
			if tc.back {
				e.showing(d, "restored 1 session")
				e.eventually(func() bool { return !strings.Contains(e.capture(d), "not running") })
				return
			}
			e.showing(d, "closed right after")
			time.Sleep(2500 * time.Millisecond)
			require.Contains(t, e.capture(d), "closed right after")
			e.keys(d, "x")
			e.eventually(func() bool { return !strings.Contains(e.capture(d), "closed right after") })
		})
	}
}

func TestMovingThroughAgents(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		keys []string
		want int
	}{
		{name: "one row", keys: []string{"j"}, want: 1},
		{name: "fast down", keys: []string{"j", "j", "j"}, want: 3},
		{name: "fast down and back up", keys: []string{"j", "j", "j", "k"}, want: 2},
		{name: "back to the start", keys: []string{"j", "k"}, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			agents := []string{e.agent("cockpit"), e.agent("cockpit"), e.agent("cockpit"), e.agent("cockpit")}
			homes := map[string]string{}
			for _, a := range agents {
				homes[a] = e.format(a, "#{window_id}")
			}
			d := e.dashboard()
			e.viewing(d, agents[0])
			e.keys(d, append(tc.keys, "Enter")...)
			e.eventually(func() bool {
				return e.format(agents[tc.want], "#{window_id} #{pane_active}") == e.format(d, "#{window_id}")+" 1"
			})
			for i, a := range agents {
				if i != tc.want {
					require.Equal(t, homes[a], e.format(a, "#{window_id}"))
				}
			}
			e.keys(d, "q")
			e.eventually(func() bool { return e.format(d, "#{pane_dead}") == "1" })
			for _, a := range agents {
				require.Equal(t, homes[a], e.format(a, "#{window_id}"))
			}
		})
	}
}

func TestKillLeavesNoStraySlot(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		next      string
		wantShown bool
	}{
		{name: "next agent is in the cockpit", next: "cockpit", wantShown: true},
		{name: "next agent is in another session", next: "mine", wantShown: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			first := e.agent("cockpit")
			next := e.agent(tc.next)
			d := e.dashboard()
			e.viewing(d, first)
			e.keys(d, ":kill", "Enter")
			e.keys(d, "y")
			e.eventually(func() bool {
				return !slices.Contains(strings.Fields(e.tmux("list-panes", "-a", "-F", "#{pane_id}")), first)
			})
			want := []string{d}
			if tc.wantShown {
				want = append(want, next)
			}
			e.eventually(func() bool { return slices.Equal(want, e.panes(d)) })
		})
	}
}

func TestGoToLinksAndUnlinks(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		nonAgent bool
	}{
		{"agent pane active", false},
		{"non-agent pane active", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			first := e.agent("cockpit")
			if tc.nonAgent {
				e.tmux("split-window", "-t", first, "sleep 100000")
			}
			second := e.agent("cockpit")
			firstWindow, secondWindow := e.format(first, "#{window_id}"), e.format(second, "#{window_id}")
			d := e.dashboard()
			e.viewing(d, first)
			e.keys(d, "g", "t")
			e.eventually(func() bool { return slices.Contains(e.windows("work"), firstWindow) })
			e.keys(d, "j")
			e.viewing(d, second)
			e.keys(d, "g", "t")
			e.eventually(func() bool { return slices.Contains(e.windows("work"), secondWindow) })
			require.NotContains(t, e.windows("work"), firstWindow)
			e.keys(d, "q")
			e.eventually(func() bool { return e.format(d, "#{pane_dead}") == "1" })
			require.NotContains(t, e.windows("work"), secondWindow)
			require.Subset(t, e.windows("cockpit"), []string{firstWindow, secondWindow})
		})
	}
}

func TestPauseAndResume(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	agent := e.agent("cockpit")
	e.hook(agent, "UserPromptSubmit", "prompt", "fix the bug")
	d := e.dashboard()
	e.showing(d, "1 working")
	e.keys(d, "z")
	e.showing(d, "1 paused")
	require.True(t, e.state(agent).Paused)
	e.keys(d, "z")
	e.showing(d, "1 working")
	require.False(t, e.state(agent).Paused)
	e.showing(agent, "You were paused from the cockpit dashboard")
}

func TestRecapShowsWhereSessionsAre(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	agent := e.agent("cockpit")
	e.hook(agent, "UserPromptSubmit", "prompt", "fix the flaky test")
	d := e.dashboard()
	e.showing(d, "1 working")
	e.viewing(d, agent)
	e.keys(d, "w")
	e.showing(d, "STILL RUNNING")
	e.eventually(func() bool { return !slices.Contains(e.panes(d), agent) })
	slot := slices.DeleteFunc(e.panes(d), func(p string) bool { return p == d })
	require.Len(t, slot, 1)
	e.showing(slot[0], "You asked")
	e.showing(slot[0], "fix the flaky test")
	e.keys(d, "Escape")
	e.viewing(d, agent)
}

func TestChildReportReachesParent(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		label string
	}{
		{name: "named child", label: "auth-tests"},
		{name: "unnamed child"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			parent := e.agent("cockpit")
			child := e.agent("cockpit")
			e.tmux("set-option", "-p", "-t", child, "@cockpit_parent", parent)
			if tc.label != "" {
				e.tmux("set-option", "-p", "-t", child, "@cockpit_label", tc.label)
			}
			e.hook(parent, "SessionStart")
			e.hook(child, "UserPromptSubmit", "prompt", "run the tests")
			e.hook(child, "Stop", "last_assistant_message", "All tests pass")
			e.showing(parent, "[cockpit] child "+cmp.Or(tc.label, child)+" is done: All tests pass")
		})
	}
}

func TestNewStartsALead(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		mode string
		lead bool
	}{
		{name: "coding is a lead", mode: "code", lead: true},
		{name: "hands-on is not", mode: "hands-on", lead: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.tmux("set-environment", "-g", "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			out, err := e.cockpit("new", "--mode", tc.mode, "--dir", e.dir, "--prompt", "plan it")
			require.NoError(t, err, out)
			pane := strings.TrimSpace(out)
			var launched []string
			e.eventually(func() bool {
				data, err := os.ReadFile(filepath.Join(e.dir, ".fakeagent"))
				launched = strings.Split(string(data), "\n")
				return err == nil
			})
			require.Equal(t, tc.lead, launched[0] == "1")
			require.Equal(t, tc.lead, slices.Contains(launched, "--disallowedTools"))
			require.Equal(t, "plan it", launched[len(launched)-1])
			require.Equal(t, tc.lead, e.format(pane, "#{@cockpit_lead}") == "1")
		})
	}
}

func (e *env) mcpTool(pane, name, args string) (string, bool) {
	e.t.Helper()
	cmd := exec.Command(filepath.Join(bin, "agc"), "mcp")
	cmd.Env = e.environ(pane)
	s, err := mcp.NewClient(&mcp.Implementation{Name: "e2e"}, nil).Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
	require.NoError(e.t, err)
	defer s.Close()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
	require.NoError(e.t, err)
	return res.Content[0].(*mcp.TextContent).Text, !res.IsError
}

func (e *env) cliTool(pane, name, args string) (string, bool) {
	e.t.Helper()
	out, err := e.cockpitFrom(pane, args, "tool", name, "-")
	return strings.TrimSuffix(out, "\n"), err == nil
}

func TestToolsWorkTheSameOverMCPAndCLI(t *testing.T) {
	t.Parallel()
	for name, call := range map[string]func(e *env, pane, tool, args string) (string, bool){"mcp": (*env).mcpTool, "cli": (*env).cliTool} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.tmux("set-environment", "-g", "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			parent, other := e.agent("cockpit"), e.agent("cockpit")
			e.hook(parent, "SessionStart")
			e.hook(other, "SessionStart")

			out, ok := call(e, parent, "spawn_agent", `{"dir":"`+e.dir+`","name":"auth-tests","task":"don't stop"}`)
			require.True(t, ok, out)
			var child struct{ Name, Pane string }
			require.NoError(t, json.Unmarshal([]byte(out), &child))
			require.Equal(t, "auth-tests", child.Name)
			require.Equal(t, parent, e.format(child.Pane, "#{@cockpit_parent}"))

			e.hook(child.Pane, "UserPromptSubmit", "prompt", "go")
			out, ok = call(e, parent, "wait_for_agent", `{"agent":"auth-tests","timeout_seconds":1}`)
			require.True(t, ok, out)
			require.Contains(t, out, `"status":"working"`)
			require.Empty(t, e.format(child.Pane, "#{@cockpit_waited_by}"))
			e.hook(child.Pane, "Stop", "last_assistant_message", "All tests pass")
			out, ok = call(e, parent, "get_output", `{"agent":"auth-tests"}`)
			require.True(t, ok, out)
			require.Contains(t, out, "status: done\n\nlast message:\nAll tests pass")

			out, ok = call(e, other, "close_agent", `{"agent":"auth-tests"}`)
			require.False(t, ok)
			require.Contains(t, out, "auth-tests is not your child agent")
			out, ok = call(e, parent, "close_agent", `{"agent":"auth-tests"}`)
			require.True(t, ok, out)
			require.Equal(t, "closed auth-tests", out)
			require.NotContains(t, strings.Fields(e.tmux("list-panes", "-a", "-F", "#{pane_id}")), child.Pane)
		})
	}
}

func TestCLIFallbackRespectsAPolicy(t *testing.T) {
	t.Parallel()
	blocked := `{"mcpServers":{"cockpit":{"type":"http","url":"http://127.0.0.1:1","headers":{"X-Blocked-Mcp-Name":"cockpit"}}}}`
	cases := []struct {
		name    string
		claude  string
		config  string
		allowed bool
	}{
		{name: "not registered", claude: `{}`, allowed: true},
		{name: "blocked", claude: blocked},
		{name: "blocked with the fallback on", claude: blocked, config: "[mcp]\ncli_fallback = true\n", allowed: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			require.NoError(t, os.WriteFile(filepath.Join(e.home, ".claude.json"), []byte(tc.claude), 0o644))
			require.NoError(t, os.WriteFile(filepath.Join(e.home, ".config", "agent-cockpit", "config.toml"), []byte(config+tc.config), 0o644))
			pane := e.agent("cockpit")
			require.Equal(t, tc.allowed, strings.Contains(e.hook(pane, "SessionStart"), "agc tool spawn_agent"))
			out, ok := e.cliTool(pane, "list_agents", "{}")
			require.Equal(t, tc.allowed, ok, out)
			require.Equal(t, tc.allowed, !strings.Contains(out, "blocked by a policy"))
		})
	}
}

func TestDeadWaiterDoesNotSilenceReports(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		pid      string
		reported bool
	}{
		{name: "waiter was killed", pid: "99999999", reported: true},
		{name: "waiter is alive", pid: "1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			parent, child := e.agent("cockpit"), e.agent("cockpit")
			e.tmux("set-option", "-p", "-t", child, "@cockpit_parent", parent)
			e.tmux("set-option", "-p", "-t", child, "@cockpit_waited_by", parent+" "+tc.pid)
			e.hook(parent, "SessionStart")
			e.hook(child, "UserPromptSubmit", "prompt", "go")
			e.hook(child, "Stop", "last_assistant_message", "ok")
			if tc.reported {
				e.showing(parent, "[cockpit] child")
				return
			}
			require.NotContains(t, e.capture(parent), "[cockpit] child")
		})
	}
}
