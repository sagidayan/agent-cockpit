package mcpserver

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/control"
	"github.com/sagidayan/agent-cockpit/internal/modes"
	"github.com/sagidayan/agent-cockpit/internal/paths"
	"github.com/sagidayan/agent-cockpit/internal/projects"
	"github.com/sagidayan/agent-cockpit/internal/state"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
)

type spawnArgs struct {
	Project  string `json:"project,omitempty" jsonschema:"project name from list_projects (or use dir)"`
	Dir      string `json:"dir,omitempty" jsonschema:"absolute directory to work in (or use project)"`
	Task     string `json:"task" jsonschema:"self-contained first prompt for the agent"`
	Agent    string `json:"agent,omitempty" jsonschema:"claude, codex or opencode (default: the project's agent, else yours)"`
	Name     string `json:"name,omitempty" jsonschema:"short kebab-case name you and the user will call this child by, e.g. auth-tests (default: the ticket or project name); cockpit adds a number if it is taken"`
	Label    string `json:"label,omitempty" jsonschema:"old name for name"`
	Type     string `json:"type,omitempty" jsonschema:"session type from list_types (default code); ticket works on the ticket in ticket (bug, task or investigation)"`
	Mode     string `json:"mode,omitempty" jsonschema:"old name for type"`
	Ticket   string `json:"ticket,omitempty" jsonschema:"for types that take a ticket: ticket key or URL, e.g. SP-1234 or a GitHub issue URL"`
	Worktree bool   `json:"worktree,omitempty" jsonschema:"work in a new git worktree on a cockpit/<label> branch from the folder's HEAD, so parallel agents in one repo don't share a checkout"`
}

type spawnResult struct {
	Name string `json:"name"`
	Pane string `json:"pane"`
	Kind string `json:"kind"`
	Dir  string `json:"dir"`
	Next string `json:"next"`
}

type projectInfo struct {
	Name  string `json:"name"`
	Dir   string `json:"dir"`
	Agent string `json:"agent,omitempty"`
}

type projectList struct {
	Projects []projectInfo `json:"projects"`
}

type typeInfo struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Ticket      bool   `json:"needs_ticket,omitempty"`
}

type typeList struct {
	Types []typeInfo `json:"types"`
}

func listTypes(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, typeList, error) {
	cfg, err := config.Load()
	out := typeList{Types: []typeInfo{}}
	for _, m := range spawnable(modes.All(cfg.Modes)) {
		out.Types = append(out.Types, typeInfo{m.Name, m.Title, m.Description, m.Input == modes.InputTicket})
	}
	return nil, out, err
}

func spawnable(all []config.Mode) []config.Mode {
	var found []config.Mode
	for _, m := range all {
		if m.Input == modes.InputDir || m.Input == modes.InputTicket {
			found = append(found, m)
		}
	}
	return found
}

func listProjects(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, projectList, error) {
	list, err := projects.Load()
	if err != nil {
		return nil, projectList{}, err
	}
	out := projectList{Projects: make([]projectInfo, len(list))}
	for i, p := range list {
		out.Projects[i] = projectInfo{p.Name, paths.Expand(p.Dir), p.Agent}
	}
	return nil, out, nil
}

func spawnAgent(_ context.Context, _ *mcp.CallToolRequest, in spawnArgs) (*mcp.CallToolResult, spawnResult, error) {
	r, err := spawnRequest(in)
	if err != nil {
		return nil, spawnResult{}, err
	}
	return start(r)
}

func start(r control.Request) (*mcp.CallToolResult, spawnResult, error) {
	session, err := control.Session()
	if err != nil {
		return nil, spawnResult{}, err
	}
	live, err := agents.List()
	if err != nil {
		return nil, spawnResult{}, err
	}
	r.Label = control.UniqueLabel(live, cmp.Or(r.Label, r.Name, filepath.Base(r.Dir)))
	pane, err := control.Spawn(session, r)
	if pane == "" {
		return nil, spawnResult{}, err
	}
	next := fmt.Sprintf("wait_for_agent(%q), then get_output and get_diff; send_task to give feedback", r.Label)
	return nil, spawnResult{r.Label, pane, r.Kind, r.Dir, next}, nil
}

func spawnRequest(in spawnArgs) (control.Request, error) {
	cfg, err := config.Load()
	if err != nil {
		return control.Request{}, err
	}
	caller := os.Getenv("TMUX_PANE")
	if err := checkDepth(caller, cfg.Spawn.MaxDepth); err != nil {
		return control.Request{}, err
	}
	name := cmp.Or(in.Type, in.Mode, modes.Code)
	m, ok := modes.Find(spawnable(modes.All(cfg.Modes)), name)
	if !ok {
		return control.Request{}, fmt.Errorf("no type %q that works in a folder, call list_types", name)
	}
	spec, err := spawnSpec(in)
	if err != nil {
		return control.Request{}, err
	}
	spec.Label, spec.Ticket, spec.Worktree = cmp.Or(in.Name, in.Label), in.Ticket, in.Worktree
	r, err := modes.Build(m, spec)
	if err != nil {
		return control.Request{}, err
	}
	r.Kind, r.Parent = cmp.Or(r.Kind, callerKind(caller), "claude"), caller
	return r, nil
}

func checkDepth(caller string, max int) error {
	if caller == "" || max <= 0 {
		return nil
	}
	panes, err := tmux.ListPanes()
	if err != nil {
		return err
	}
	parents := make(map[string]string, len(panes))
	for _, p := range panes {
		parents[p.ID] = p.Parent
	}
	if level(caller, parents) >= max {
		return fmt.Errorf("agent nesting limit reached (%d levels, [spawn] max_depth in config.toml): do this work yourself instead of spawning", max)
	}
	return nil
}

func level(pane string, parents map[string]string) int {
	n := 0
	for id := pane; id != "" && n <= len(parents); id = parents[id] {
		n++
	}
	return n
}

func spawnSpec(in spawnArgs) (modes.Spec, error) {
	if (in.Project == "") == (in.Dir == "") {
		return modes.Spec{}, errors.New("set exactly one of project or dir")
	}
	if in.Project == "" {
		return dirSpec(in)
	}
	list, err := projects.Load()
	if err != nil {
		return modes.Spec{}, err
	}
	p, ok := projects.Find(list, in.Project)
	if !ok {
		return modes.Spec{}, fmt.Errorf("no project %q, call list_projects", in.Project)
	}
	return modes.Spec{Kind: cmp.Or(in.Agent, p.Agent), Dir: paths.Expand(p.Dir), Name: p.Name, Task: in.Task}, nil
}

func dirSpec(in spawnArgs) (modes.Spec, error) {
	dir := filepath.Clean(paths.Expand(in.Dir))
	if info, err := os.Stat(dir); err != nil || !info.IsDir() || !filepath.IsAbs(dir) {
		return modes.Spec{}, fmt.Errorf("not an absolute directory: %s", in.Dir)
	}
	return modes.Spec{Kind: in.Agent, Dir: dir, Task: in.Task}, nil
}

func callerKind(pane string) string {
	if pane == "" {
		return ""
	}
	a, err := state.Load(pane)
	if err != nil {
		return ""
	}
	return a.Kind
}
