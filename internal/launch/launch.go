package launch

import "strings"

var commands = map[string]string{
	"claude":   "claude",
	"codex":    "codex",
	"opencode": "opencode --standalone",
}

var resumeArgs = map[string]string{
	"claude":   "--resume",
	"codex":    "resume",
	"opencode": "--session",
}

const LeadEnv = "COCKPIT_LEAD"

const Fallback = "If the cockpit MCP tools (spawn_agent, wait_for_agent, get_output...) are missing or fail to connect, run the same tools from your shell. `agc tool` lists them with their arguments, and this runs one:\n\n" +
	"agc tool spawn_agent - <<'EOF'\n{\"dir\": \"/path\", \"name\": \"auth-tests\", \"task\": \"...\"}\nEOF\n\n" +
	"Run wait_for_agent in the background, or keep its timeout_seconds below your shell's own time limit and call it again. If agc says the tools are blocked by a policy, tell the user and stop: do not work around it."

const LeadPrompt = `You are a lead session in agent-cockpit. You talk with the user, hold the context, plan and delegate. You do not change anything yourself: no file edits, commits, pushes, builds, test runs, deploys, ticket or PR updates, and no monitoring. Your file edit tools are blocked and your shell only runs read-only commands (reading and searching files, git log/diff/status/show, gh and jira views, kubectl get/describe/logs).

When something needs doing, spawn a child with the cockpit spawn_agent tool and give it a self-contained brief: the goal, the files, decisions and constraints that matter, what is already ruled out, and what to report back. Pass worktree: true when several children work in one repo. Then wait_for_agent, review with get_output and get_diff (review_agent for an independent review), send fixes with send_task, and close_agent once the work is done. Keep children's reports short so your context stays focused on the user's goals.

Answer questions about the code yourself by reading it. Ask the user before anything outward-facing.

` + Fallback

func Command(kind, resumeID string, lead bool) string {
	command := commands[kind]
	if arg, ok := resumeArgs[kind]; ok && resumeID != "" {
		command += " " + arg + " " + Quote(resumeID)
	}
	return withRole(kind, command, role("", lead), lead)
}

var promptArgs = map[string]string{
	"claude":   "",
	"codex":    "",
	"opencode": "--prompt ",
}

func Start(kind, prompt, system string, lead bool) string {
	arg, ok := promptArgs[kind]
	if !ok {
		return ""
	}
	system = role(system, lead)
	if kind != "claude" {
		prompt = join(system, prompt)
	}
	command := commands[kind]
	if prompt != "" {
		command += " " + arg + Quote(prompt)
	}
	return withRole(kind, command, system, lead)
}

func role(system string, lead bool) string {
	if lead {
		return join(LeadPrompt, system)
	}
	return system
}

func join(parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, "\n\n")
}

func withRole(kind, command, system string, lead bool) string {
	if command == "" {
		return ""
	}
	if kind == "claude" {
		var flags []string
		if lead {
			flags = append(flags, "--disallowedTools Edit,Write,NotebookEdit")
		}
		if system != "" {
			flags = append(flags, "--append-system-prompt "+Quote(system))
		}
		command = strings.Join(append([]string{"claude"}, flags...), " ") + strings.TrimPrefix(command, "claude")
	}
	if lead {
		command = LeadEnv + "=1 " + command
	}
	return command
}

func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
