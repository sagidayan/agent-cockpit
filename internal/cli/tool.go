package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/sagidayan/agent-cockpit/internal/mcpconfig"
	"github.com/sagidayan/agent-cockpit/internal/mcpserver"
)

type schema struct {
	Properties map[string]struct {
		Description string `json:"description"`
	} `json:"properties"`
	Required []string `json:"required"`
}

func tool(args []string) error {
	if len(args) > 2 {
		return errUsage
	}
	ctx := context.Background()
	if len(args) == 0 {
		tools, err := mcpserver.Tools(ctx)
		if err != nil {
			return err
		}
		return printTools(os.Stdout, tools)
	}
	if err := mcpconfig.CheckFallback(); err != nil {
		return err
	}
	input := ""
	if len(args) == 2 {
		input = args[1]
	}
	if input == "-" {
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		input = string(data)
	}
	out, err := mcpserver.Call(ctx, args[0], input)
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func printTools(w io.Writer, tools []*mcp.Tool) error {
	for _, t := range tools {
		data, err := json.Marshal(t.InputSchema)
		if err != nil {
			return err
		}
		var s schema
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		fmt.Fprintf(w, "%s: %s\n", t.Name, t.Description)
		for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
			need := ""
			if slices.Contains(s.Required, name) {
				need = " (required)"
			}
			fmt.Fprintf(w, "    %s%s: %s\n", name, need, s.Properties[name].Description)
		}
		fmt.Fprintln(w)
	}
	return nil
}
