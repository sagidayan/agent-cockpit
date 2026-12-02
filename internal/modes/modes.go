package modes

import (
	"cmp"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/control"
	"github.com/sagidayan/agent-cockpit/internal/paths"
	"github.com/sagidayan/agent-cockpit/internal/worktree"
)

const (
	Code    = "code"
	HandsOn = "hands-on"
	Review  = "review"
	Ticket  = "ticket"
	Chat    = "chat"

	InputDir    = "dir"
	InputURL    = "url"
	InputTicket = "ticket"
	InputNone   = "none"
	InputTemp   = "temp"
)

const reviewPrompt = `Review it. Report: a short summary, bugs and risks (with file:line), and concrete suggestions.
Do not push, approve or comment on the PR unless I ask.`

const ticketPrompt = `Work out what it asks for:
- a bug: reproduce it, find the root cause, fix it and add a test that fails without the fix.
- a task or feature: implement it, with tests.
- an investigation or question: dig in and report what you found, with evidence (file:line, commands, data). Change code only if the ticket asks for it.
If the ticket is unclear, say what is missing before guessing.
Do not commit, push or update the ticket unless I ask.`

var preambles = map[string]string{
	InputURL:    "Pull request: {{.URL}}\nRead it with the gh CLI: the description, diff and comments. Clone the repo into this folder if you need the code.",
	InputTicket: "Ticket: {{.Ticket}}\nRead it first, with its comments, using the matching CLI (jira for a Jira key or URL, gh for a GitHub issue).",
}

var lead = true

var builtin = []config.Mode{
	{Name: Code, Title: "Coding", Description: "lead a project: plans with you, delegates changes to child agents", Input: InputDir, Lead: &lead},
	{Name: HandsOn, Title: "Hands-on", Description: "work in a project folder and make the changes itself", Input: InputDir},
	{Name: Review, Title: "PR review", Description: "review a pull request", Input: InputURL, Prompt: reviewPrompt},
	{Name: Ticket, Title: "Ticket", Description: "lead work on a ticket: bug, task or investigation", Input: InputTicket, Prompt: ticketPrompt, Lead: &lead},
	{Name: Chat, Title: "Chat", Description: "ask questions in a disposable folder", Input: InputTemp},
}

type Inputs struct {
	Task, URL, Ticket, Dir, Project string
}

func All(custom []config.Mode) []config.Mode {
	all := slices.Clone(builtin)
	for _, c := range custom {
		c.Name = cmp.Or(aliases[c.Name], c.Name)
		if i := slices.IndexFunc(all, func(m config.Mode) bool { return m.Name == c.Name }); i >= 0 {
			all[i] = merge(all[i], c)
		} else {
			all = append(all, merge(config.Mode{Title: c.Name, Input: InputDir}, c))
		}
	}
	return all
}

func merge(base, over config.Mode) config.Mode {
	return config.Mode{
		Name:        cmp.Or(over.Name, base.Name),
		Title:       cmp.Or(over.Title, base.Title),
		Description: cmp.Or(over.Description, base.Description),
		Input:       cmp.Or(over.Input, base.Input),
		Agent:       cmp.Or(over.Agent, base.Agent),
		System:      cmp.Or(over.System, base.System),
		Prompt:      cmp.Or(over.Prompt, base.Prompt),
		Lead:        cmp.Or(over.Lead, base.Lead),
	}
}

var aliases = map[string]string{"bug": Ticket}

func Find(all []config.Mode, name string) (config.Mode, bool) {
	name = cmp.Or(aliases[name], name)
	i := slices.IndexFunc(all, func(m config.Mode) bool { return m.Name == name })
	if i < 0 {
		return config.Mode{}, false
	}
	return all[i], true
}

func Prompt(m config.Mode, in Inputs) (string, error) {
	text := preambles[m.Input] + "\n\n" + m.Prompt
	if !strings.Contains(m.Prompt, ".Task") {
		text += "\n\n{{.Task}}"
	}
	return render(m.Name, text, in)
}

func System(m config.Mode, in Inputs) (string, error) {
	return render(m.Name, m.System, in)
}

func render(name, text string, in Inputs) (string, error) {
	t, err := template.New(name).Parse(text)
	if err != nil {
		return "", fmt.Errorf("type %s: %w", name, err)
	}
	var b strings.Builder
	if err := t.Execute(&b, in); err != nil {
		return "", fmt.Errorf("type %s: %w", name, err)
	}
	return strings.TrimSpace(b.String()), nil
}

func repoAndNumber(raw string) (repo, number string) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return "", ""
	}
	for i, p := range parts[:len(parts)-1] {
		if p == "pull" || p == "merge_requests" {
			return parts[1], parts[i+1]
		}
	}
	return parts[1], ""
}

func ReviewDir(raw string) string {
	repo, number := repoAndNumber(raw)
	id := strings.Trim(repo+"-"+number, "-")
	return filepath.Join(paths.ReviewRoot, cmp.Or(id, "review"))
}

func ReviewName(raw string) string {
	repo, number := repoAndNumber(raw)
	switch {
	case repo != "" && number != "":
		return "review " + repo + "#" + number
	case repo != "":
		return "review " + repo
	}
	return "review"
}

var ticketKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*-\d+$`)

func TicketName(ticket string) string {
	ticket = strings.TrimSpace(ticket)
	if strings.Contains(ticket, "/") && !strings.Contains(ticket, "://") {
		ticket = "https://" + ticket
	}
	u, err := url.Parse(ticket)
	if err != nil || u.Host == "" {
		return cmp.Or(ticket, Ticket)
	}
	parts := slices.DeleteFunc(strings.Split(u.Path, "/"), func(p string) bool { return p == "" || p == "-" })
	if i := slices.Index(parts, "issues"); i > 0 && i+1 < len(parts) {
		return parts[i-1] + "#" + parts[i+1]
	}
	key := u.Query().Get("selectedIssue")
	if i := slices.IndexFunc(parts, ticketKey.MatchString); i >= 0 {
		key = cmp.Or(key, parts[i])
	}
	if key == "" && len(parts) > 0 {
		key = parts[len(parts)-1]
	}
	return cmp.Or(key, Ticket)
}

type Spec struct {
	Kind, Dir, Name, Label, Task, URL, Ticket, Project string
	Worktree                                           bool
}

func TakesDir(m config.Mode) bool {
	return !slices.Contains([]string{InputURL, InputNone, InputTemp}, m.Input)
}

func Build(m config.Mode, s Spec) (control.Request, error) {
	if s.Worktree && !TakesDir(m) {
		return control.Request{}, fmt.Errorf("a worktree needs a type that works in a folder, not %s", m.Name)
	}
	in := Inputs{Task: s.Task, URL: s.URL, Ticket: s.Ticket, Dir: s.Dir, Project: s.Project}
	if _, _, err := texts(m, in); err != nil {
		return control.Request{}, err
	}
	dir, name := s.Dir, s.Name
	switch m.Input {
	case InputURL:
		if s.URL == "" {
			return control.Request{}, errors.New("a PR URL is required")
		}
		dir, name = cmp.Or(dir, ReviewDir(s.URL)), cmp.Or(name, ReviewName(s.URL))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return control.Request{}, err
		}
	case InputTemp:
		if dir == "" {
			var err error
			if dir, err = paths.NewChat(); err != nil {
				return control.Request{}, err
			}
		}
		name = cmp.Or(name, m.Name)
	case InputNone:
		home, _ := os.UserHomeDir()
		dir, name = cmp.Or(dir, home), cmp.Or(name, m.Name)
	case InputTicket:
		if s.Ticket == "" {
			return control.Request{}, errors.New("a ticket is required")
		}
		name = cmp.Or(name, TicketName(s.Ticket))
		fallthrough
	default:
		if dir == "" {
			return control.Request{}, errors.New("a directory is required")
		}
		if s.Worktree {
			var err error
			if dir, err = worktree.Create(dir, cmp.Or(s.Label, name, filepath.Base(dir))); err != nil {
				return control.Request{}, err
			}
		}
	}
	in.Dir = dir
	prompt, system, err := texts(m, in)
	if err != nil {
		return control.Request{}, err
	}
	return control.Request{Kind: cmp.Or(s.Kind, m.Agent), Dir: dir, Name: name, Label: s.Label, Prompt: prompt, System: system, Mode: m.Name, Lead: IsLead(m)}, nil
}

func texts(m config.Mode, in Inputs) (prompt, system string, err error) {
	if prompt, err = Prompt(m, in); err != nil {
		return "", "", err
	}
	system, err = System(m, in)
	return prompt, system, err
}

func IsLead(m config.Mode) bool {
	return m.Lead != nil && *m.Lead
}
