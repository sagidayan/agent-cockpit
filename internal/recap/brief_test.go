package recap

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/gitdiff"
	"github.com/sagidayan/agent-cockpit/internal/transcript"
)

func TestSections(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, in string
		want     [][2]string
	}{
		{name: "four lines", in: "Goal: a\nDone: b\nWhere it is: c\nNext: d", want: [][2]string{{"Goal", "a"}, {"Done", "b"}, {"Where it is", "c"}, {"Next", "d"}}},
		{name: "bold labels and wrapped text", in: "**Goal:** a\nmore of a\n\n**Next**: d", want: [][2]string{{"Goal", "a more of a"}, {"Next", "d"}}},
		{name: "no labels", in: "just text", want: [][2]string{{"", "just text"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, Sections(tc.in))
		})
	}
}

func TestPrompt(t *testing.T) {
	t.Parallel()
	it := Item{Name: "auth", Kind: "claude", Project: "api", Status: "needs_input", Changes: "2 files changed, +5 -1: a.go, b.go"}
	b := Briefing{
		HasPlace: true, Place: gitdiff.Place{Branch: "fix", Base: "origin/main", Ahead: 1},
		Goal: "fix the login", Recent: []transcript.Message{{Role: transcript.User, Text: "go"}, {Role: transcript.Tool, Text: "Bash"}},
	}
	p := prompt(it, b)
	for _, want := range []string{"Goal:", "Session: auth, a claude agent in api, status needs input.", "Git: branch fix, 1 commit ahead of origin/main, 0 uncommitted files.", "Changes: 2 files changed", "First task:\nfix the login", "user: go\ntool: Bash"} {
		require.Contains(t, p, want)
	}
}

func TestWithoutTmux(t *testing.T) {
	t.Parallel()
	require.Equal(t, []string{"HOME=/h", "TMUXX=1"}, withoutTmux([]string{"TMUX=/s,1,0", "HOME=/h", "TMUX_PANE=%1", "COCKPIT_LEAD=1", "TMUXX=1"}))
}

func TestSummarizeAndCache(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	bin := t.TempDir()
	args := filepath.Join(bin, "args")
	script := "#!/bin/sh\necho \"$@\" > " + args + "\ncat > /dev/null\nprintf '%s\\n' '{\"result\":\"Goal: fix it\\nNext: ship\",\"total_cost_usd\":0.001}'\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	path := filepath.Join(dir, "s.jsonl")
	require.NoError(t, os.WriteFile(path, []byte(`{"type":"user","message":{"content":"fix the bug"}}`+"\n"), 0o644))
	it := Item{Key: "s1", Name: "auth", Dir: dir, Transcript: path}

	b := Gather(it)
	require.Equal(t, "fix the bug", b.Goal)
	require.True(t, b.Material())
	require.Empty(t, b.Summary)

	b, err := Summarize(context.Background(), it, b, "haiku")
	require.NoError(t, err)
	require.Equal(t, "Goal: fix it\nNext: ship", b.Summary)
	require.InDelta(t, 0.001, b.CostUSD, 1e-9)
	used, err := os.ReadFile(args)
	require.NoError(t, err)
	require.Contains(t, string(used), "-p --model haiku --output-format json")
	require.Contains(t, string(used), "--strict-mcp-config")

	require.Equal(t, "Goal: fix it\nNext: ship", Gather(it).Summary)
	require.NoError(t, os.WriteFile(path, []byte(`{"type":"user","message":{"content":"fix the other bug"}}`+"\n"), 0o644))
	require.Empty(t, Gather(it).Summary)
}
