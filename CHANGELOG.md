# Changelog

## v0.0.14

- The dashboard stays quick with many agents:
  - Moving through the list no longer waits for the viewer. It shows the agent you stop on, and needs 2 tmux calls instead of 9.
  - It reads a transcript again only when it changed, looks for dead MCP servers every 10 seconds instead of every second, and never starts a refresh while one is still running.

## v0.0.13

- CLI fallback: `agc tool` runs every MCP tool from the shell with the same arguments, results and rules, so agents can still delegate when the MCP server is missing or died. New claude sessions, leads and the skill know to use it. Run `agc init` to update the skill.
- When a policy blocks the MCP server (a security tool replaced its entry, or Claude's managed settings deny it), the fallback stays off until you set `cli_fallback = true` under `[mcp]`. The dashboard shows **⚠ MCP blocked**, or a quiet **CLI mode** once it's on, instead of **⚠ MCP down**.
- A `wait_for_agent` that gets killed no longer silences the child's `[cockpit]` reports.
- The dashboard remembers which parents are expanded when you quit and start it again.
- Restore is more reliable:
  - It waits until each agent is really running, and reports the ones that closed right after starting instead of counting them as restored. In the dashboard the reason stays until you retry or dismiss it.
  - The banner shows up as soon as a saved agent stops, not only when the dashboard starts, and stays after a partly failed restore.
  - A stopped child whose parent is still running is offered too, and comes back under that parent.
  - Agents without a conversation id are no longer offered, since they came back empty. `/clear` and `/resume` in claude no longer leave the old conversation behind as something to restore.
- The old `cockpit` command is gone, use `agc`. `make install` removes its link. If you upgrade from v0.0.10 or older, run `agc init` once.

## v0.0.12

- Fix a false "⚠ MCP down" on every claude and opencode agent since the rename: the check now recognizes `agent-cockpit mcp` and `agc mcp` servers.

## v0.0.11

- The command is now `agent-cockpit`, with a short `agc` link, so it doesn't clash with [Cockpit](https://cockpit-project.org/) on Linux servers. `cockpit` still works until v0.0.13 and prints a note. Run `agc init` once so the hooks and MCP server point at the new binary.
- `agc init` now installs the cockpit skill for Claude Code (`~/.claude/skills/cockpit/`) and keeps it up to date, saving a different existing one as `SKILL.md.bak`.
- `make install` puts it where the OS expects: `~/.local/bin` on Linux, `/usr/local/bin` on macOS (with `sudo` if needed), or `PREFIX=...`. `make uninstall` removes it.
- Recap: `w` in the dashboard, `:recap` or `agc recap` shows where every session is at, to start the day: what needs you, what is ready to review, what is still running, what is idle and what closed lately. Moving through it shows a brief of each session in the viewer (goal, done, where it is, next, plus its branch and changes), written by a small model and cached. `[recap] summarize = false` turns the briefs off.

## v0.0.10

- Children have names instead of pane ids. `spawn_agent` takes a `name` (default: the ticket or project, with a number added if taken), every MCP tool takes that name, and the parent gets `[cockpit] child auth-tests is done`. Pane ids still work.
- `:kill` no longer leaves an empty viewer pane in the dashboard when the next agent can't be shown there.

## v0.0.9

- Your own session types: `:type` opens a wizard for a name, description, what it starts from, agent, whether it leads, a system prompt and a first message, saved as a Markdown file in `~/.config/agent-cockpit/types/`. `:type edit` and `:type rm` change or delete one. Cockpit wraps your prompts with its own (lead instructions, ticket and PR reading).
- Leads can see the types with `list_types` and start children of any folder-based type with `spawn_agent`'s `type`.
- "Mode" is now called "type": `cockpit new --type`, `[[type]]` in `config.toml`. `--mode`, `mode` and `[[mode]]` still work.

## v0.0.8

- Coding and ticket sessions you start are now **leads**: you talk to them, they hold the context and plan, and they delegate the work to children with a focused brief, then review it. A lead can't edit files (claude's edit tools are disabled) and its shell only runs read-only commands, enforced by the cockpit hook for claude and opencode. Leads show a **lead** tag and stay leads across restart and restore. Run `cockpit init` to update the hook.
- New **Hands-on** mode for a session that makes changes itself. `lead = false` on a mode in `config.toml` turns leads off for it.
- The "Bug fix" mode is now **Ticket** (`--mode ticket`, `mode: "ticket"`): it reads the ticket and fixes a bug, implements a task, or reports findings for an investigation. Its agents are named after the ticket (`SP-1234`). `bug` still works as an alias.
- Directory paths autocomplete wherever cockpit asks for one: `:project add <name> <dir>` and `:new <dir>` list matching folders and `tab` completes them, and `tab` opens the highlighted folder in the new-session folder step.

## v0.0.7

- Fix: `:restart` no longer loses the agent's saved state (status, pause, touched repos, closed children's cost) when the old session's exit hook fires during the relaunch.
- Claude and OpenCode agents can no longer kill parts of your tmux server from their shell (`kill-server`, `kill-session`, `kill-window`, `kill-pane`, `respawn-*`, `unlink-window` without `-L`/`-S`). Run `cockpit init` to install the new hook.
- End-to-end tests run cockpit against a throwaway tmux server (`make e2e`), locally and in CI on Linux and macOS.
- The agent list draws a real tree (├─ └─ │), and a collapsed parent shows how many agents are under it and what state they are in, so a grandchild that needs you is visible without expanding.
- `h` / `←` collapses a parent or jumps to it, `E` expands or collapses everything, `?` help scrolls, overlays show their keys in the footer, and long names no longer push flags off narrow cards.
- Restore brings back every agent cockpit did not close itself, also after a shutdown or crash: the snapshot is kept current while the dashboard runs instead of only on a clean quit. Restore keeps going past failures and says which agents did not come back.

## v0.0.6

- Pause and resume: `z` pauses the selected agent and its children (interrupts the working ones and marks them **⏸ paused**), `z` again resumes them with a note that cockpit paused them. `Z` pauses everything working, or resumes all paused. A cockpit pause is kept apart from an interrupt you make inside the agent, and survives restore.
- Fix: `:stop` and pause now interrupt opencode, which needs Esc twice.
- Fix: sending a prompt or restarting an agent no longer overwrites newer saved state, such as repos handed over by a closed child.

## v0.0.5

- Fix: returning from `gt` now unlinks the agent's window from your session even when its editor pane is the active one.

## v0.0.4

- The dashboard runs in the tmux session you start it from again, with agents in the `cockpit` session, and `m` and `gt` work as before.
- Cockpit only touches panes it manages: the `cockpit` session, agents it started, the dashboard and its viewer, agents handed over with `m` and agents that spawn children through it. `m` now moves only the agent's pane when it shares a window with other panes.
- The README notes that cockpit was built with AI coding agents.

## v0.0.3

- Cockpit only ever changes its own `cockpit` tmux session. Agents in your other sessions are listed read-only, every mutating tmux command is checked against its target's session, and `kill-server` / `kill-session` are refused. `cockpit` run from another session opens its dashboard in the `cockpit` session. `m` / `:move` are gone and `gt` switches within the `cockpit` session.
- Every agent can delegate to child agents, so the master mode is gone. The guidance on splitting work and closing children now comes with the cockpit MCP server.
- New bug fix mode: give it a ticket key or URL and a project, it reads the ticket, fixes the bug and adds a regression test. In the wizard, `cockpit new --mode bug --ticket` and `spawn_agent` with `mode: "bug"`.
- `d` and `get_diff` show every repo the agent touched: its folder, repos cloned inside a temp folder, repos of files it edited elsewhere and its children's repos, also after they were closed. Edited files outside git are listed.
- The dashboard flags claude and opencode agents whose cockpit MCP server is gone (**⚠ MCP down**) and tells you how to reconnect.
- The agent list keeps a fixed order: new agents join at the bottom, and `J`/`K` (or `pgdn`/`pgup`) move the selected one down or up. The order survives restarts.
- Vim-style keys: `gg` / `G` jump to the first / last agent, and go-to is now `gt` instead of `g`.
<<<<<<< HEAD
- `d` and `get_diff` list edited files that git ignores. `mcp.log` rotates past 1 MiB, and claude installed through npm is checked for MCP health too.
=======
- `:closed` lists the last 20 closed agents with their last reply, diff summary and cost, and resumes one with `enter`.
- `:group` shows a header per project above its agents, keeping your order inside each group.
>>>>>>> 0510747 (Add a recently closed list and grouping by project)
- `:restart` and `cockpit restart` relaunch an agent in its pane, resuming its session, so an agent whose MCP server died gets a fresh one.
- Closing an agent removes its worktree and branch when they hold no changes; `:clean` removes leftover clean cockpit worktrees.
- A parent's card shows the cost of its whole tree, closed children included (`tree_cost_usd` in `list_agents` and `cockpit list --json`). An optional `[budget] tree_usd` flags and notifies when a tree passes it.
- A claude parent gets a `[cockpit]` line in its pane when a child finishes or needs input, unless it is already waiting on that child. Off with `[spawn] notify_parent = false`.
- New `review_agent` MCP tool: spawns a read-only reviewer of an agent's changes, for a review-then-fix loop.
- The MCP server no longer dies when a tool panics, and logs its start, exit and panics to `~/.local/state/agent-cockpit/mcp.log`.

## v0.0.2

- Answer an agent's permission prompt from the dashboard: `p`, then `y` approve once, `a` approve always or `n` deny (Claude Code and OpenCode).
- Detail panel (`i`): the full last prompt and reply plus the recent conversation, updated live.
- Run a coding agent in its own git worktree: a step in the new-session wizard, `cockpit new --worktree`, and `worktree: true` on `spawn_agent`.
- Masters close finished children with the new `close_agent` MCP tool.
- Notifications are no longer lost when Claude ends a turn from its background daemon.
- `get_diff` shows committed, uncommitted and untracked work since the branch left the default branch, like `d`.
- CI runs lint and tests on Linux and macOS for every push and pull request.

## v0.0.1

First release: the dashboard, the new-session wizard (coding, PR review, master and chat), master agents through the MCP server, the dedicated tmux session, go-to, move, favorites, restore, diff review and the CLI.
