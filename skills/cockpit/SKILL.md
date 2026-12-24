---
name: cockpit
description: Drive other coding agents (claude, codex, opencode) running in tmux via the agent-cockpit CLI (`agc`). Use to list running agents and their status, get a recap of where every session is at, spawn a new agent in a project/dir, start a PR review, a ticket or a quick chat, send a prompt or task to another agent, wait for it, read its output, interrupt/kill it, label or favorite it, restore last session's agents, or manage cockpit projects. Triggers on "cockpit", "agc", "spawn an agent", "start an agent in <repo>", "tell the <x> agent to", "what are my agents doing", "where are we at", "recap", "review this PR in a new agent", "work on this ticket in a new agent", "fan out to agents".
---

# Cockpit

`agc` (short for `agent-cockpit`) drives coding agents running in tmux. `TARGET` = agent name (its label, e.g. `auth-tests`), window name, or pane id (`%12`).

If the `cockpit` MCP server is connected, prefer its tools (`list_agents`, `list_projects`, `list_types`, `spawn_agent`, `send_task`, `wait_for_agent`, `get_output`, `get_diff`, `review_agent`, `close_agent`) - agents spawned that way become children of this session, and any agent can spawn its own. Every tool takes the agent's name. Close a child with `close_agent` (or `agc kill`) once its work is done and reviewed. If those tools are missing or fail to connect, run the same ones from the shell with `agc tool`.

## When the MCP tools are missing

`agc tool` runs the same tools with the same arguments, results and rules (parent links, nesting limit, close only your own children):

```sh
agc tool                                   # list the tools and their arguments
agc tool list_agents
agc tool get_output '{"agent":"auth-tests"}'
agc tool spawn_agent - <<'EOF'
{"dir": "/path/to/repo", "name": "auth-tests", "task": "self-contained brief", "worktree": true}
EOF
```

- Pass tasks and prompts through a quoted heredoc like above, so quotes in the text don't break the command. In a lead session, use exactly that form.
- `wait_for_agent` blocks. Run it in the background, or keep `timeout_seconds` below your shell's own time limit and call it again while the status is `working` or `background`.
- If `agc` says the tools are blocked by a policy, tell the user and stop. Don't change `cli_fallback` yourself, edit the MCP config, or do the same thing through `agc new`, `agc send` or raw tmux.

The commands below are for the user's own actions and for sessions that aren't your children.

## Commands

```sh
agc recap                          # where every session is at: needs you, ready to review, running, idle, closed lately
agc list --json                    # pane, kind, status, session, window, label, mode, parent, dir, project, message, stats
agc project list                   # named dirs; add NAME [DIR] | rm NAME

agc new [--type code|hands-on|review|ticket|chat|<custom>] [--agent claude|codex|opencode] \
  [--project NAME | --dir DIR] [--url PR_URL] [--ticket KEY_OR_URL] [--name WINDOW] [--label NAME] [--prompt TASK] [--worktree]
                                   # prints the new pane id
agc send TARGET "text"             # or: ... | agc send TARGET -
agc stop TARGET                    # interrupt (Esc)
agc kill TARGET                    # close pane (+ its editor pane; deletes a chat's temp folder, and its worktree + branch if they hold no changes)
agc restart TARGET                 # relaunch in the same pane resuming its session (fixes "MCP down")
agc label TARGET [TEXT]            # no TEXT clears
agc fav [TARGET | resume N|LABEL|NAME | rm N]
agc restore                        # resume agents from last snapshot
```

Types:
- `code` (default): a lead in `--project`/`--dir` that plans with the user and delegates the work to children. `--worktree` runs it in a new git worktree on a `cockpit/<label>` branch, use it when several agents work in one repo.
- `hands-on`: like `code`, but makes the changes itself.
- `review`: reviews `--url` in `/tmp/prs/<repo>-<number>`.
- `ticket`: works on `--ticket` (a key like `SP-1234` or an issue URL) in `--project`/`--dir`: a bug, a task or an investigation. Takes `--worktree` too.
- `chat`: a plain Q&A session in a disposable temp folder.
- The user's own types (`list_types`, or `~/.config/agent-cockpit/types/`).

Statuses in JSON: `working`, `background`, `needs_input`, `done`, `idle`, `paused`.

## Rules

- Find this session's own pane first (`$TMUX_PANE`) and never send/stop/kill it.
- `recap`, `list`, `project list`, `fav` (no args) and the `agc tool` reads (`list_agents`, `list_projects`, `list_types`, `wait_for_agent`, `get_output`, `get_diff`) are read-only - run freely.
- `new`, `send`, `stop`, `kill`, `restart`, `label`, `fav TARGET`, `restore` and `project add/rm` affect other agents (cockpit refuses them for agents it doesn't manage, until the user hands one over with `m` in the dashboard) - confirm with the user first unless they explicitly asked for that action. Always confirm before `kill` and `restart`.
- Resolve the target from `list --json` before acting; if a name is ambiguous, use the pane id.
- Call agents by their names when talking to the user, not by pane ids.
