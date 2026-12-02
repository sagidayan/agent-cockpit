package modes

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/paths"
)

func TestReviewNameAndDir(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, url, wantName, wantDir string
	}{
		{"github pr", "https://github.com/acme/payments-service/pull/42", "review payments-service#42", "/tmp/prs/payments-service-42"},
		{"github pr files tab", "https://github.com/acme/web/pull/7/files", "review web#7", "/tmp/prs/web-7"},
		{"gitlab mr", "https://gitlab.com/acme/web/-/merge_requests/3", "review web#3", "/tmp/prs/web-3"},
		{"repo without number", "https://github.com/acme/web", "review web", "/tmp/prs/web"},
		{"not a url", "nonsense", "review", "/tmp/prs/review"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.wantName, ReviewName(tc.url))
			require.Equal(t, tc.wantDir, ReviewDir(tc.url))
		})
	}
}

func TestTicketName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, ticket, want string
	}{
		{"jira key", "SP-1234", "SP-1234"},
		{"jira browse url", "https://acme.atlassian.net/browse/SP-1234", "SP-1234"},
		{"jira board url", "https://acme.atlassian.net/jira/software/projects/SP/boards/1?selectedIssue=SP-9", "SP-9"},
		{"github issue", "https://github.com/acme/web/issues/77", "web#77"},
		{"linear url", "https://linear.app/acme/issue/ENG-5/crash-on-save", "ENG-5"},
		{"gitlab issue", "https://gitlab.com/acme/web/-/issues/5", "web#5"},
		{"github issue without scheme", "github.com/acme/web/issues/8", "web#8"},
		{"host only", "https://acme.atlassian.net/", "ticket"},
		{"padded key", "  SP-3 ", "SP-3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, TicketName(tc.ticket))
		})
	}
}

func TestBuild(t *testing.T) {
	t.Parallel()
	all := All([]config.Mode{
		{Name: "docs", Prompt: "Write docs: {{.Task}}"},
		{Name: "audit", Input: InputTicket, System: "You audit {{.Project}}.", Prompt: "Check {{.Dir}}"},
		{Name: "broken", Prompt: "{{.Nope"},
		{Name: Review, Agent: "codex"},
	})
	mode := func(name string) config.Mode {
		m, ok := Find(all, name)
		require.True(t, ok)
		return m
	}
	cases := []struct {
		name       string
		mode       string
		spec       Spec
		wantErr    string
		wantKind   string
		wantName   string
		wantPrompt string
		wantSystem string
	}{
		{name: "code passes task through", mode: Code, spec: Spec{Kind: "claude", Dir: "/a", Task: "fix it"}, wantKind: "claude", wantPrompt: "fix it"},
		{name: "code needs dir", mode: Code, spec: Spec{Kind: "claude"}, wantErr: "directory is required"},
		{name: "review needs url", mode: Review, spec: Spec{}, wantErr: "PR URL is required"},
		{name: "review uses mode agent and url", mode: Review, spec: Spec{URL: "https://github.com/o/r/pull/9"}, wantKind: "codex", wantName: "review r#9", wantPrompt: "Pull request: https://github.com/o/r/pull/9\nRead it with the gh CLI"},
		{name: "review appends notes", mode: Review, spec: Spec{URL: "https://github.com/o/r/pull/9", Task: "focus on auth"}, wantKind: "codex", wantPrompt: "unless I ask.\n\nfocus on auth"},
		{name: "ticket needs a ticket", mode: Ticket, spec: Spec{Kind: "claude", Dir: "/a"}, wantErr: "a ticket is required"},
		{name: "ticket needs dir", mode: Ticket, spec: Spec{Kind: "claude", Ticket: "SP-12"}, wantErr: "directory is required"},
		{name: "ticket names itself after the ticket", mode: Ticket, spec: Spec{Kind: "claude", Dir: "/a", Ticket: "SP-12"}, wantKind: "claude", wantName: "SP-12", wantPrompt: "Ticket: SP-12\nRead it first"},
		{name: "chat gets a disposable folder", mode: Chat, spec: Spec{Kind: "claude", Task: "what is a rune?"}, wantKind: "claude", wantName: "chat", wantPrompt: "what is a rune?"},
		{name: "custom type", mode: "docs", spec: Spec{Kind: "claude", Dir: "/a", Task: "api"}, wantKind: "claude", wantPrompt: "Write docs: api"},
		{name: "custom type wraps its prompts", mode: "audit", spec: Spec{Kind: "claude", Dir: "/a", Ticket: "SP-3", Project: "api", Task: "be quick"}, wantKind: "claude", wantPrompt: "Ticket: SP-3\nRead it first, with its comments, using the matching CLI (jira for a Jira key or URL, gh for a GitHub issue).\n\nCheck /a\n\nbe quick", wantSystem: "You audit api."},
		{name: "broken template", mode: "broken", spec: Spec{Kind: "claude", Dir: "/a"}, wantErr: "type broken"},
		{name: "worktree needs a repo", mode: Code, spec: Spec{Kind: "claude", Dir: "/a", Worktree: true}, wantErr: "/a is not in a git repository"},
		{name: "worktree needs a folder type", mode: Chat, spec: Spec{Kind: "claude", Worktree: true}, wantErr: "worktree needs a type that works in a folder"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, err := Build(mode(tc.mode), tc.spec)
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantKind, r.Kind)
			require.Equal(t, tc.mode, r.Mode)
			if tc.wantName != "" {
				require.Equal(t, tc.wantName, r.Name)
			}
			require.Contains(t, r.Prompt, tc.wantPrompt)
			require.Equal(t, tc.wantSystem, r.System)
			if tc.mode == Chat {
				t.Cleanup(func() { _ = os.RemoveAll(r.Dir) })
				require.True(t, paths.IsChat(r.Dir))
				require.DirExists(t, r.Dir)
			}
		})
	}
}

func TestLead(t *testing.T) {
	t.Parallel()
	off := false
	on := true
	all := All([]config.Mode{{Name: "bug", Lead: &off}, {Name: "docs"}, {Name: "plan", Lead: &on}})
	cases := []struct {
		mode string
		want bool
	}{
		{mode: Code, want: true},
		{mode: HandsOn, want: false},
		{mode: Review, want: false},
		{mode: Ticket, want: false},
		{mode: Chat, want: false},
		{mode: "docs", want: false},
		{mode: "plan", want: true},
	}
	for _, tc := range cases {
		m, ok := Find(all, tc.mode)
		require.True(t, ok)
		require.Equal(t, tc.want, IsLead(m), tc.mode)
	}
}
