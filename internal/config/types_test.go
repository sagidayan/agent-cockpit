package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseType(t *testing.T) {
	t.Parallel()
	lead := true
	cases := []struct {
		name string
		data string
		want Mode
	}{
		{
			name: "full",
			data: "---\ntitle: Security review\ndescription: look for holes\ninput: dir\nagent: claude\nlead: true\n---\n\n## System\n\nYou are paranoid.\n\n## Prompt\n\nAudit {{.Dir}}.\n{{.Task}}\n",
			want: Mode{Name: "sec", Title: "Security review", Description: "look for holes", Input: "dir", Agent: "claude", Lead: &lead, System: "You are paranoid.", Prompt: "Audit {{.Dir}}.\n{{.Task}}"},
		},
		{name: "body only", data: "Just do {{.Task}}\n", want: Mode{Name: "sec", Prompt: "Just do {{.Task}}"}},
		{name: "prompt section only", data: "---\ntitle: T\n---\n## Prompt\nGo\n", want: Mode{Name: "sec", Title: "T", Prompt: "Go"}},
		{name: "bad lead ignored", data: "---\nlead: maybe\n---\nGo", want: Mode{Name: "sec", Prompt: "Go"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, ParseType("sec", tc.data))
		})
	}
}

func TestFormatTypeRoundTrips(t *testing.T) {
	t.Parallel()
	lead := false
	m := Mode{Name: "sre", Title: "SRE", Description: "on call", Input: "ticket", Agent: "codex", Lead: &lead, System: "Be careful.\n\nAsk first.", Prompt: "Look at {{.Ticket}}"}
	require.Equal(t, m, ParseType("sre", FormatType(m)))
}

func TestTypeName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		title string
		want  string
	}{
		{title: "Security review", want: "security-review"},
		{title: "  SRE / on-call!! ", want: "sre-on-call"},
		{title: "Ticket", want: "ticket"},
		{title: "!!!", want: ""},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, TypeName(tc.title))
	}
}
