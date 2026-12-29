package agents

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sagidayan/agent-cockpit/internal/config"
	"github.com/sagidayan/agent-cockpit/internal/mcpconfig"
)

const (
	mcpGrace = 30 * time.Second
	mcpEvery = 10 * time.Second
)

type MCPState string

const (
	MCPUp      MCPState = ""
	MCPDown    MCPState = "down"
	MCPBlocked MCPState = "blocked"
	MCPOnCLI   MCPState = "cli"
)

var (
	mcpKinds = []string{"claude", "opencode"}
	helpers  = []string{"daemon", "bg-spare", "bg-pty-host"}
)

type process struct {
	ppid string
	age  time.Duration
	args []string
}

var lastProcesses struct {
	sync.Mutex
	at    time.Time
	procs map[string]process
}

func processes() map[string]process {
	last := &lastProcesses
	last.Lock()
	defer last.Unlock()
	if time.Since(last.at) < mcpEvery {
		return last.procs
	}
	out, err := exec.Command("ps", "-axo", "pid=,ppid=,etime=,args=").Output()
	if err != nil {
		return nil
	}
	last.at, last.procs = time.Now(), parseProcesses(string(out))
	return last.procs
}

func MarkMCP(live []Live) {
	procs := processes()
	for i := range live {
		if mcpDown(live[i].Kind, live[i].PID, procs) {
			live[i].MCP = whyDown(live[i].Kind)
		}
	}
}

func whyDown(kind string) MCPState {
	if kind != "claude" {
		return MCPDown
	}
	status, err := mcpconfig.Load()
	if err != nil {
		return MCPDown
	}
	cfg, _ := config.Load()
	return downState(status, cfg.MCP.CLIFallback)
}

func downState(status mcpconfig.Status, fallback bool) MCPState {
	switch {
	case status == mcpconfig.Gateway:
		return MCPUp
	case status == mcpconfig.Blocked && fallback:
		return MCPOnCLI
	case status == mcpconfig.Blocked:
		return MCPBlocked
	}
	return MCPDown
}

func parseProcesses(out string) map[string]process {
	procs := map[string]process{}
	for line := range strings.SplitSeq(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		procs[f[0]] = process{f[1], elapsed(f[2]), f[3:]}
	}
	return procs
}

func elapsed(etime string) time.Duration {
	var days int
	if d, clock, ok := strings.Cut(etime, "-"); ok {
		days, _ = strconv.Atoi(d)
		etime = clock
	}
	secs := 0
	for part := range strings.SplitSeq(etime, ":") {
		n, _ := strconv.Atoi(part)
		secs = secs*60 + n
	}
	return time.Duration(days*86400+secs) * time.Second
}

func mcpDown(kind, pid string, procs map[string]process) bool {
	if pid == "" || !slices.Contains(mcpKinds, kind) {
		return false
	}
	var agentAge time.Duration
	for p, proc := range procs {
		if !descends(p, pid, procs) {
			continue
		}
		switch name := command(proc.args); {
		case slices.Contains(mcpconfig.Commands, name):
			if len(proc.args) > 1 && proc.args[1] == "mcp" {
				return false
			}
		case name == kind:
			agentAge = max(agentAge, proc.age)
		}
	}
	return agentAge > mcpGrace
}

func command(args []string) string {
	if len(args) > 1 && filepath.Base(args[0]) == "node" {
		return filepath.Base(args[1])
	}
	return filepath.Base(args[0])
}

func descends(p, root string, procs map[string]process) bool {
	for range len(procs) {
		if p == root {
			return true
		}
		next, ok := procs[p]
		if !ok || next.ppid == p || len(next.args) > 1 && slices.Contains(helpers, next.args[1]) {
			return false
		}
		p = next.ppid
	}
	return false
}
