package mcpserver

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/changes"
	"github.com/sagidayan/agent-cockpit/internal/control"
	"github.com/sagidayan/agent-cockpit/internal/state"
	"github.com/sagidayan/agent-cockpit/internal/tmux"
)

const (
	messageLimit = 300
	diffLimit    = 50_000
)

type agentArgs struct {
	Agent string `json:"agent" jsonschema:"agent name from list_agents, e.g. auth-tests (a pane id like %12 also works)"`
}

type sendArgs struct {
	Agent  string `json:"agent" jsonschema:"agent name from list_agents, e.g. auth-tests (a pane id like %12 also works)"`
	Prompt string `json:"prompt" jsonschema:"the task to give the agent"`
}

type waitArgs struct {
	Agent          string `json:"agent" jsonschema:"agent name from list_agents, e.g. auth-tests (a pane id like %12 also works)"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"max seconds to wait (default 300, max 1800)"`
}

type outputArgs struct {
	Agent string `json:"agent" jsonschema:"agent name from list_agents, e.g. auth-tests (a pane id like %12 also works)"`
	Lines int    `json:"lines,omitempty" jsonschema:"terminal lines to capture (default 100)"`
}

type agentInfo struct {
	Name       string       `json:"name"`
	Pane       string       `json:"pane"`
	Kind       string       `json:"kind"`
	Session    string       `json:"session"`
	WindowName string       `json:"window_name"`
	Cwd        string       `json:"cwd"`
	Mode       string       `json:"mode,omitempty"`
	Parent     string       `json:"parent,omitempty"`
	Status     state.Status `json:"status"`
	Message    string       `json:"message"`
	UpdatedAt  time.Time    `json:"updated_at"`
	Stats      *state.Stats `json:"stats,omitempty"`
	TreeCost   float64      `json:"tree_cost_usd,omitempty"`
}

type agentList struct {
	Agents []agentInfo `json:"agents"`
}

func toInfo(l agents.Live, live []agents.Live) agentInfo {
	info := agentInfo{
		Name:       l.Name(),
		Pane:       l.Pane.ID,
		Kind:       l.Kind,
		Session:    l.Session,
		WindowName: l.WindowName,
		Cwd:        l.Pane.Cwd,
		Mode:       l.Mode,
		Parent:     parentName(l, live),
		Status:     l.Status,
		Message:    truncate(l.Message, messageLimit),
		UpdatedAt:  l.UpdatedAt,
	}
	if l.HasStats {
		info.Stats = &l.Stats
	}
	return info
}

func parentName(l agents.Live, live []agents.Live) string {
	if i := slices.IndexFunc(live, func(p agents.Live) bool { return p.ID == l.Parent }); i >= 0 {
		return live[i].Name()
	}
	return l.Parent
}

func find(target string) (agents.Live, []agents.Live, error) {
	live, err := agents.List()
	if err != nil {
		return agents.Live{}, nil, err
	}
	l, err := pick(live, target)
	return l, live, err
}

func pick(live []agents.Live, target string) (agents.Live, error) {
	l, err := control.Match(live, target)
	if err != nil {
		return agents.Live{}, fmt.Errorf("%w: call list_agents for agent names", err)
	}
	return l, nil
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

func listAgents(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, agentList, error) {
	live, err := agents.List()
	if err != nil {
		return nil, agentList{}, err
	}
	out := agentList{Agents: make([]agentInfo, 0, len(live))}
	for _, l := range live {
		info := toInfo(l, live)
		info.TreeCost = agents.TreeCost(live, l)
		out.Agents = append(out.Agents, info)
	}
	return nil, out, nil
}

func sendTask(_ context.Context, _ *mcp.CallToolRequest, in sendArgs) (*mcp.CallToolResult, agentInfo, error) {
	l, live, err := find(in.Agent)
	if err != nil {
		return nil, agentInfo{}, err
	}
	if err := control.Send(l, in.Prompt); err != nil {
		return nil, agentInfo{}, err
	}
	l.Status, l.Prompt, l.Message, l.Paused = state.Working, in.Prompt, "", false
	return nil, toInfo(l, live), nil
}

func waitForAgent(ctx context.Context, _ *mcp.CallToolRequest, in waitArgs) (*mcp.CallToolResult, agentInfo, error) {
	l, live, err := find(in.Agent)
	if err != nil {
		return nil, agentInfo{}, err
	}
	defer control.Waiting(l.ID, os.Getenv("TMUX_PANE"))()
	deadline := time.After(time.Duration(waitSeconds(in.TimeoutSeconds)) * time.Second)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for l.Status == state.Working || l.Status == state.Background {
		select {
		case <-ctx.Done():
			return nil, agentInfo{}, ctx.Err()
		case <-deadline:
			return nil, toInfo(l, live), nil
		case <-tick.C:
		}
		if l.Agent, err = state.Load(l.ID); err != nil {
			return nil, agentInfo{}, err
		}
		l.Agent = agents.Current(l.Agent)
	}
	return nil, toInfo(l, live), nil
}

func waitSeconds(requested int) int {
	if requested <= 0 {
		return 300
	}
	return min(requested, 1800)
}

func getOutput(_ context.Context, _ *mcp.CallToolRequest, in outputArgs) (*mcp.CallToolResult, any, error) {
	l, _, err := find(in.Agent)
	if err != nil {
		return nil, nil, err
	}
	lines := in.Lines
	if lines <= 0 {
		lines = 100
	}
	screen, err := tmux.Capture(l.ID, lines)
	if err != nil {
		return nil, nil, err
	}
	return text(fmt.Sprintf("status: %s\n\nlast message:\n%s\n\npane output:\n%s", l.Status, l.Message, screen)), nil, nil
}

func getDiff(_ context.Context, _ *mcp.CallToolRequest, in agentArgs) (*mcp.CallToolResult, any, error) {
	live, err := agents.List()
	if err != nil {
		return nil, nil, err
	}
	l, err := pick(live, in.Agent)
	if err != nil {
		return nil, nil, err
	}
	diff := changes.Diff(l, live)
	if diff == "" {
		return text("no changes found in the repos " + l.Name() + " or its children touched"), nil, nil
	}
	return text(truncate(changes.Summary(diff)+diff, diffLimit)), nil, nil
}

func truncate(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return strings.ToValidUTF8(s[:limit], "") + fmt.Sprintf("\n[truncated: showing %d of %d bytes]", limit, len(s))
}
