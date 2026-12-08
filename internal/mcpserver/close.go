package mcpserver

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sagidayan/agent-cockpit/internal/agents"
	"github.com/sagidayan/agent-cockpit/internal/control"
)

func closeAgent(_ context.Context, _ *mcp.CallToolRequest, in agentArgs) (*mcp.CallToolResult, any, error) {
	live, err := agents.List()
	if err != nil {
		return nil, nil, err
	}
	tree, err := closable(live, in.Agent, os.Getenv("TMUX_PANE"))
	if err != nil {
		return nil, nil, err
	}
	var closed, notes []string
	for _, a := range tree {
		note, err := control.Kill(a)
		if err != nil {
			return nil, nil, err
		}
		closed = append(closed, a.Name())
		if note != "" {
			notes = append(notes, note)
		}
	}
	return text(strings.Join(append([]string{"closed " + strings.Join(closed, ", ")}, notes...), "\n")), nil, nil
}

func closable(live []agents.Live, target, caller string) ([]agents.Live, error) {
	a, err := pick(live, target)
	if err != nil {
		return nil, err
	}
	if caller == "" || a.Parent != caller {
		return nil, fmt.Errorf("%s is not your child agent; you can only close agents you spawned", a.Name())
	}
	return agents.Subtree(live, a), nil
}
