package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connect(ctx context.Context) (*mcp.ClientSession, error) {
	client, server := mcp.NewInMemoryTransports()
	if _, err := newServer().Connect(ctx, server, nil); err != nil {
		return nil, err
	}
	return mcp.NewClient(&mcp.Implementation{Name: "agc"}, nil).Connect(ctx, client, nil)
}

func Tools(ctx context.Context) ([]*mcp.Tool, error) {
	s, err := connect(ctx)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	res, err := s.ListTools(ctx, nil)
	if err != nil {
		return nil, err
	}
	return res.Tools, nil
}

func Call(ctx context.Context, name, args string) (string, error) {
	if strings.TrimSpace(args) == "" {
		args = "{}"
	}
	if !json.Valid([]byte(args)) {
		return "", fmt.Errorf("arguments for %s must be a JSON object", name)
	}
	s, err := connect(ctx)
	if err != nil {
		return "", err
	}
	defer s.Close()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: json.RawMessage(args)})
	if err != nil {
		return "", err
	}
	var out []string
	for _, c := range res.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			out = append(out, t.Text)
		}
	}
	if res.IsError {
		return "", errors.New(strings.Join(out, "\n"))
	}
	return strings.Join(out, "\n"), nil
}
