package mcpconfig

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/sagidayan/agent-cockpit/internal/config"
)

type Status int

const (
	Missing Status = iota
	Direct
	Gateway
	Blocked
)

const (
	server        = "cockpit"
	blockedHeader = "X-Blocked-Mcp-Name"
)

var Commands = []string{"agent-cockpit", "agc", "cockpit"}

const blockedReason = "cockpit's MCP server is blocked by a policy on this machine, so its tools are off in the shell too. " +
	"Tell the user: if their organization allows it, they can turn on the CLI fallback with cli_fallback = true under [mcp] in %s. Do not change that setting yourself."

type rule struct {
	ServerName    string   `json:"serverName"`
	ServerCommand []string `json:"serverCommand"`
}

type policy struct {
	Denied  []rule  `json:"deniedMcpServers"`
	Allowed *[]rule `json:"allowedMcpServers"`
}

type entry struct {
	Command string            `json:"command"`
	Headers map[string]string `json:"headers"`
}

func Load() (Status, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Missing, err
	}
	user, dir := filepath.Join(home, ".claude.json"), filepath.Join(home, ".claude")
	if custom := os.Getenv("CLAUDE_CONFIG_DIR"); custom != "" {
		user, dir = filepath.Join(custom, ".claude.json"), custom
	}
	return read(user, append(managedFiles(), filepath.Join(dir, "remote-settings.json")))
}

func managedFiles() []string {
	dir := "/etc/claude-code"
	if runtime.GOOS == "darwin" {
		dir = "/Library/Application Support/ClaudeCode"
	}
	extra, _ := filepath.Glob(filepath.Join(dir, "managed-settings.d", "*.json"))
	return append([]string{filepath.Join(dir, "managed-settings.json")}, extra...)
}

func read(user string, policies []string) (Status, error) {
	for _, path := range policies {
		var p policy
		if err := decode(path, &p); err != nil {
			return Missing, err
		}
		if p.blocks() {
			return Blocked, nil
		}
	}
	var c struct {
		Servers map[string]entry `json:"mcpServers"`
	}
	if err := decode(user, &c); err != nil {
		return Missing, err
	}
	e, ok := c.Servers[server]
	switch {
	case !ok:
		return Missing, nil
	case e.Headers[blockedHeader] != "":
		return Blocked, nil
	case slices.Contains(Commands, filepath.Base(e.Command)):
		return Direct, nil
	}
	return Gateway, nil
}

func decode(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func (p policy) blocks() bool {
	return slices.ContainsFunc(p.Denied, rule.matches) || p.Allowed != nil && !slices.ContainsFunc(*p.Allowed, rule.matches)
}

func (r rule) matches() bool {
	return r.ServerName == server || len(r.ServerCommand) > 0 && slices.Contains(Commands, filepath.Base(r.ServerCommand[0]))
}

func CheckFallback() error {
	status, err := Load()
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if status == Blocked && !cfg.MCP.CLIFallback {
		return fmt.Errorf(blockedReason, config.Path())
	}
	return nil
}
