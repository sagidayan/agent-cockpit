# agent-cockpit

TUI cockpit for running and steering Claude Code, Codex and OpenCode agents in tmux, with an MCP server so agents can run agents.

![agent-cockpit dashboard](docs/screenshot.png)

> **Disclaimer:** this tool was built with AI coding agents. The code is reviewed and tested, but it may still have rough edges, so use it with care and report anything odd.

## Install

From a clone:

```sh
make install   # or: make init, which also runs agent-cockpit init
```

It installs `agent-cockpit` with a short `agc` link, in `~/.local/bin` on Linux and `/usr/local/bin` on macOS (with `sudo` if that folder isn't writable). `make install PREFIX=~/.local` picks another place, and `make uninstall` removes it. It warns when the folder isn't on your `PATH`.

Or download a binary for macOS or Linux (amd64 / arm64) from [Releases](https://github.com/sagidayan/agent-cockpit/releases) and put it on your `PATH`:

```sh
tar -xzf agent-cockpit_v0.0.11_darwin_arm64.tar.gz
mv agent-cockpit_v0.0.11_darwin_arm64/agent-cockpit agent-cockpit_v0.0.11_darwin_arm64/agc /usr/local/bin/
```

Or with Go (then add an `agc` link yourself if you want it):

```sh
go install github.com/sagidayan/agent-cockpit/cmd/agent-cockpit@latest
```

When upgrading on macOS, replace the binary (`mv`) rather than `cp` over it, or the kernel kills it for an invalid code signature. `agc version` prints the installed version.

The command used to be called `cockpit`, which clashes with [Cockpit](https://cockpit-project.org/) on Linux servers. That name is gone since v0.0.13, and `make install` removes its old `cockpit` link. If you upgrade from v0.0.10 or older, run `agc init` once so the hooks and MCP server point at the new binary.

Other targets: `make build`, `make uninstall`, `make test`, `make e2e`, `make lint`, `make clean`.

Runs on macOS and Linux (Windows via WSL). Requires tmux.

## Setup

```sh
agc init      # asks per agent; -y to accept all
```

For each installed agent it adds the status hooks (keeping your existing ones, with a `.bak` backup) and registers the `cockpit` MCP server. For claude it also routes `statusLine` through `agc statusline` to collect model, context, cost and lines changed - your own statusline command is saved in the config and keeps running as before - and installs the [cockpit skill](#skill). It also writes a default config. Safe to re-run. Run opencode with `--standalone` so cockpit can track it.

To do it by hand instead, `agc setup <claude|codex|opencode>` prints the snippets.

The claude hooks and the opencode plugin also guard your tmux server from the agents' own shell commands. A command that would kill part of the default tmux server (`kill-server`, `kill-session`, `kill-window`, `kill-pane`, `respawn-pane`, `respawn-window`, `unlink-window`, including aliases and prefixes) is blocked before it runs, and the agent is told to use `tmux -L <name>` for test servers, or to ask you to run it. Everything else, and anything with `-L` or `-S`, runs as usual. It checks every command in pipelines, `&&`/`;` chains, subshells, `$(...)`, `env X=.. tmux` and `bash -c`, and when the tmux binary is only known at runtime (`$TMUX_BIN kill-server`) it still blocks `kill-server` and `kill-session`. Codex documents an equivalent `PreToolUse` hook, but cockpit doesn't install one for it yet since it hasn't been tested there.

MCP tools: `list_agents`, `list_projects`, `list_types`, `spawn_agent`, `send_task`, `wait_for_agent`, `get_output`, `get_diff` (same diff as `:diff`, with a file and line summary on top), `review_agent` (spawns a read-only reviewer of an agent's changes as your child; forward its findings with `send_task`), `close_agent`. Every agent can delegate: agents started with `spawn_agent` are children of the calling agent, and children can spawn their own, up to `[spawn] max_depth` levels. `list_types` lists the session types, `spawn_agent` takes a `name` to call the child by (default: the ticket or project, with a number added if taken; every tool takes that name or a pane id), `type` (e.g. `"ticket"` with a `ticket`, or [your own](#your-own-types)), and `worktree: true` to start the child in its own [worktree](#worktrees). An agent closes each child (and the child's own children) with `close_agent` once its work is done and reviewed; it can't close agents it didn't spawn. When a child finishes or needs input and its claude parent isn't blocked in `wait_for_agent` on it, cockpit types a `[cockpit] child auth-tests is done: ...` line into the parent's pane (turn off with `[spawn] notify_parent = false`).

## CLI fallback

`agc tool` runs the same MCP tools from the shell, for agents whose MCP server is missing or died:

```sh
agc tool                                       # list the tools and their arguments
agc tool get_output '{"agent":"auth-tests"}'   # or: agc tool NAME - , with the JSON on stdin
```

It goes through the same server code, so arguments, results and rules are the same. Claude sessions are told about it when they start, leads get it in their instructions, and the skill covers it. The commands go through the agent's shell, so its usual permission prompts apply.

If a policy blocks the MCP server, the fallback is off and `agc tool` says so. Cockpit sees a block when a security tool replaced the `cockpit` entry in `~/.claude.json` (an `X-Blocked-Mcp-Name` header), or when `deniedMcpServers` or `allowedMcpServers` in Claude's managed settings exclude it. If your organization is fine with the CLI, turn it on:

```toml
[mcp]
cli_fallback = true
```

## Skill

`skills/cockpit/SKILL.md` teaches an agent to drive cockpit from its shell: list agents, recap, spawn, send, wait, review. It covers the [CLI fallback](#cli-fallback) for sessions where the MCP server isn't connected, and it carries the safety rules (never touch its own pane, confirm before acting on other agents). `agc init` installs it for Claude Code at `~/.claude/skills/cockpit/` (or under `$CLAUDE_CONFIG_DIR`) and updates it on every run, keeping a different existing one as `SKILL.md.bak`.

## Use

```sh
agc   # run inside tmux
```

The dashboard runs where you start it, and agents run in the dedicated `cockpit` session. Cockpit only touches panes it manages: everything in the `cockpit` session, the agents it started (wherever they are shown), the dashboard with its viewer, agents you hand over with `m`, and agents that spawn children through it (so child reports reach them). Other panes in your sessions are read-only to it: agents you started yourself are listed, but cockpit won't send to, stop, kill, label, restart or view them until you press `m`. It never runs `kill-server` or `kill-session`.

The cockpit window splits into the agent list and a live viewer. Moving through the list swaps each agent's real pane into the viewer, and everything is swapped back on quit.

| Key | Action |
|---|---|
| `j`/`k`, `↑`/`↓` | select agent (shown live in the viewer) |
| `gg` / `G` (or `home`/`end`) | first / last agent |
| `J`/`K` (or `pgdn`/`pgup`) | move the agent down / up the list. New agents join at the bottom and the order is kept across restarts |
| `enter`, `→`, `l` | focus the viewer to interact; return with your tmux pane keys |
| `i` | details: the agent's full last prompt and reply plus the recent conversation (from the claude transcript, or the bottom of the pane for other agents). Updates live; `↑`/`↓`, `pgup`/`pgdn`, `home`/`end` or the mouse wheel scroll, `esc` closes |
| `gt` | go-to: show the agent's window in your current session (linked from its own session, unlinked when you return to the cockpit) |
| `d` | review the agent's changes in your editor (see `:diff`) |
| `m` | hand the agent and its children to cockpit: each agent pane moves into the `cockpit` session (its whole window if it is alone there, else just the pane, so your other panes stay put) and becomes managed |
| `z` | pause the agent and its children: each working one is interrupted (Esc) and marked **⏸ paused**. `z` again resumes them with a note that the pause came from cockpit. Useful before closing the laptop; a paused agent stays paused across restore |
| `Z` | pause every working agent; once nothing is working, resume all paused ones |
| `space` | expand / collapse the agent's children. A collapsed parent shows how many agents are under it and their statuses (`[3] ◆ 1 ⠋ 2`), so a child that needs you shows without expanding. The dashboard remembers what you expanded |
| `h`, `←` | collapse the selected parent, else go to its parent |
| `E` | expand every parent, or collapse all once everything is expanded |
| `s` | send a prompt without leaving the list |
| `p` | answer a permission prompt (shown when the agent needs input): see what it asks, then `y` approve once, `a` approve always (when offered) or `n` deny. Claude and OpenCode only |
| `r` | label the agent (cockpit only, tmux window name is untouched; empty clears) |
| `n` | start a new agent session (see below) |
| `1`-`9` | jump to an agent |
| `/` | filter the list live (name, repo, agent, status, prompt, reply); `esc` clears |
| `:` | run a command (tab completes commands and directories, any unique prefix works) |
| `f` / `F` | toggle favorite (★) / favorites list: `enter` jumps to a running one or resumes it, `d` removes |
| `w` | [recap](#recap): where every session is at |
| `R` / `x` | restore / dismiss sessions from last time |
| `?` | help (`↑`/`↓`, `pgup`/`pgdn` or the mouse wheel scroll, `esc` closes) |
| `q` | quit and restore all panes |

Commands:

| Command | Action |
|---|---|
| `:new [agent] [project\|dir]` | start a session (no args opens the wizard) |
| `:send <text>` | send a prompt to the selected agent |
| `:broadcast <text>` | send a prompt to every listed agent (combine with `/` to target a subset) |
| `:stop` | interrupt the selected agent (Esc) |
| `:kill` | close the selected agent's pane (asks to confirm) |
| `:restart` | close the selected agent and relaunch it in the same pane, resuming its session (asks to confirm). Label, parent, type and children are kept |
| `:clean` | remove leftover cockpit [worktrees](#worktrees) with no live agent and no changes; reports the ones it kept |
| `:rename [name]` | label the agent in cockpit (same as `r`) |
| `:sort status\|recent\|name\|cost\|location` | change the list order (favorites always stay on top); `location` is your own order |
| `:project [add <name> [dir] \| rm <name>]` | list or manage projects (dir defaults to the selected agent's) |
| `:type [new \| edit <name> \| rm <name>]` | create, edit or delete a [session type](#your-own-types) (no args opens the wizard) |
| `:diff` | open the agent's changes in a popup with `[editor] command`, else `$VISUAL`, `$EDITOR` or `less`. Covers every repo it touched: its folder (including a worktree it moved into), repos cloned inside a temp folder (any folder under `/tmp` or `$TMPDIR`, like chat and review folders), repos of files it edited elsewhere (claude, including its subagents) and its children's repos, also after they were closed. Each repo is diffed against the merge-base with the default branch, so committed, uncommitted and untracked changes all show. Edited files outside git or gitignored are listed |
| `:shell` | open a shell in the agent's directory in a popup |
| `:!<cmd>` | run a command in the agent's directory in a popup |
| `:restore` | restore sessions from last time |
| `:fav`, `:favorites` | toggle favorite / open the favorites list |
| `:recap` | same as `w`, see [Recap](#recap) |
| `:closed` | the last 20 closed agents (from the dashboard, `agc kill` or `close_agent`) with their folder, parent, last reply, diff summary and cost: `enter` resumes the conversation, `d` removes |
| `:group` | toggle a header per project or repo (worktrees join their repo) above its agents; your order is kept inside each group, `J`/`K` move within a group, and the setting is kept across restarts |
| `:goto`, `:move`, `:help`, `:quit` | |

A card with children shows its own cost and the tree total (`1.20 / tree 3.40`): itself plus all its descendants, including closed ones. The tree total is also `tree_cost_usd` in `list_agents` and `agc list --json`.

Mouse: click a card to view it, double-click to interact, scroll to move through the list (needs `set -g mouse on` in tmux; hold shift to select text).

Statuses: working, background (the turn ended but background tasks or scheduled wakeups are still pending), needs input, paused (only when cockpit paused it with `z`; an agent you interrupted yourself keeps its normal status, and typing a new prompt in a paused agent clears it), done, idle.

A claude or opencode agent whose `agc mcp` server isn't running (30s after it started) shows **⚠ MCP down**, and the footer points at `:restart` (or `agc restart TARGET`), which relaunches the agent on the same session with a fresh server. It needs a recorded session id, which the hooks store once the agent has started. The server logs its start, exit and any tool panic to `~/.local/state/agent-cockpit/mcp.log`, rotated to `mcp.log.1` past 1 MiB. If a policy blocks the server, a claude agent shows **⚠ MCP blocked** instead, or **CLI mode** when the [CLI fallback](#cli-fallback) is on. When a gateway runs the server for claude, cockpit can't see its process and shows nothing. Codex isn't checked: by default it runs MCP servers under its shared background daemon, outside the agent's process tree.

When the cockpit pane loses focus its header dims and shows "viewer has focus". This needs `set -g focus-events on` in your tmux config.

## CLI

Every action is also a subcommand, for scripts and other agents. `TARGET` is a pane id, label or window name.

```sh
pane=$(agc new --project payments --label refunds --prompt "fix the flaky refund test")
agc new --type review --url https://github.com/acme/payments-service/pull/42
agc new --type ticket --project api --ticket SP-1234 --worktree
agc new --type chat --prompt "what does SIGKILL (Code Signature Invalid) mean?"
agc new --project payments --label refunds --worktree --prompt "..."   # own git worktree, see below
agc list                      # children indented under their parent; or --json
agc recap                     # where every session is at, see Recap below
agc send refunds "also add a regression test"
git diff | agc send %12 -     # - reads stdin
agc stop refunds; agc kill refunds
agc restart refunds           # relaunch in the same pane, resuming its session
agc label %12 reviewer        # no text clears
agc fav refunds               # toggle; `agc fav` lists, `fav resume 1`, `fav rm 1`
agc restore                   # bring back agents from last time (with their children)
agc project add payments ~/Development/payments-service
```

New agents always go to the dedicated detached `cockpit` tmux session, so your own sessions stay untouched. Agents running elsewhere still show up in the list, read-only until you hand them over with `m`.

New sessions (TUI or CLI) open the configured editor in a pane to the left of the agent, in the agent's directory. It's skipped when the editor isn't installed, and closed together with the agent on `kill`.

## Recap

`w` (or `:recap`, or `agc recap`) shows where every session is at, for starting the day:

- **needs you**: waiting for your input, over budget or MCP down
- **ready to review**: not running, with uncommitted changes or commits not on the default branch
- **still running**: working or in the background
- **idle**: nothing to do and no changes
- **closed lately**: closed in the last 24 hours, or since you last opened the recap if that was longer ago (say, after a weekend)

Moving through the list shows a brief of the highlighted session in the viewer: its branch, how far ahead it is and its uncommitted files, then **Goal**, **Done**, **Where it is** and **Next**, and its changes. `enter` jumps to a running session or resumes a closed one. `agc recap` prints the same briefs.

Briefs are written by `claude -p` with a small model (`[recap] model`, Haiku by default) from the session's first task, its last 40 messages (or its terminal for codex and opencode) and its git state. It runs without tools, MCP servers, settings or hooks, so a brief costs about a tenth of a cent. Briefs are cached and only rewritten once the session has moved on, so opening the recap again is instant. Until one is ready, and with `summarize = false`, the viewer shows the facts: the first task, your last ask and its last reply.

## Session types

A session type is a template for a new session: what it starts from, which agent, whether it [leads](#leads), and its prompts.

| Type | Input | What it does |
|---|---|---|
| `code` | dir | a [lead](#leads) for a project, the task is its first prompt (default) |
| `hands-on` | dir | a coding agent that makes the changes itself, the task is its first prompt |
| `review` | url | reviews a PR in `/tmp/prs/<repo>-<number>` |
| `ticket` | ticket + dir | a [lead](#leads) that works on a ticket (key or URL, read with `jira` or `gh`): fixes a bug with a regression test, implements a task, or reports findings for an investigation. `bug` still works as an alias |
| `chat` | temp | a plain chat for questions, in a fresh `/tmp/cockpit-chats/chat-*` folder that `kill` deletes. Favorites still resume it: the history lives with the agent and the folder is recreated |

### Your own types

`:type` opens a wizard in the dashboard: a name and a one-line description, what it starts from (a folder, a ticket, a PR, nothing or a disposable folder), the agent, whether it leads, its standing instructions (system prompt) and its first message. `:type edit <name>` changes one (a built-in one too, which saves an override), `:type rm <name>` deletes it. The new type shows up in the new-session wizard, in `agc new --type <name>`, and to leads through `list_types` and `spawn_agent`.

Each type is a Markdown file in `~/.config/agent-cockpit/types/<name>.md` you can also edit by hand:

```markdown
---
title: Security review
description: audits code for holes
input: dir         # dir, ticket, url, none or temp
agent: claude      # optional
lead: false        # optional
---

## System

You are a paranoid security reviewer. Cite file:line for every finding.

## Prompt

Audit {{.Dir}} for injection and auth bugs.
```

The prompts can use `{{.Task}}`, `{{.Ticket}}`, `{{.URL}}`, `{{.Dir}}` and `{{.Project}}`. Cockpit wraps them with its own:

- **System**: a lead gets cockpit's lead instructions first, then yours. Claude takes it as `--append-system-prompt`, so it holds for the whole session. Codex and opencode have no such flag here, so they get it at the top of the first message.
- **First message**: a ticket or PR type gets cockpit's "read it with jira/gh" lines first, then your prompt. The task you type when starting is added at the end unless your prompt uses `{{.Task}}`.

Types can also live in `config.toml` as `[[type]]` (or the older `[[mode]]`) tables with the same keys.

In the TUI, the type is the first step of the new-session wizard. Any agent can split its work across children through the MCP tools; children appear in a tree under their parent.

Favoriting or restoring an agent brings back its children too.

### Leads

A `code` or `ticket` session you start (from the TUI, `:new` or `agc new`) is a **lead**: you talk to it, it holds the context and plans, and it hands the actual work to children with a self-contained brief. It reviews what they did (`get_diff`, `review_agent`) and reports back to you. Children it spawns are ordinary agents.

A lead does not change anything itself:

- claude starts with `Edit`, `Write` and `NotebookEdit` disabled and the lead instructions in its system prompt; codex and opencode get them in the first prompt.
- The cockpit hook limits a lead's shell to read-only commands: reading and searching files, `git log/diff/status/show`, `gh` and `jira` views, `kubectl get/describe/logs`, `gcloud ... list/describe`, `bq` selects and `curl` GETs. Writes, redirects to files, builds, tests and anything else are refused with a pointer to `spawn_agent`. `agc tool` is allowed, since it is how a lead delegates without the MCP server. OpenCode's `edit`, `write` and `patch` tools are refused too. Codex has no hook, so it only gets the instructions.

Leads show a **lead** tag on their card and stay leads across `:restart`, restore and favorites. Use the `hands-on` type for a session that makes changes itself, or set `lead: false` on the `code` or `ticket` type with `:type edit`. Run `agc init` after upgrading so the hook covers the edit tools.

## New session wizard

`n` opens a short wizard, one question per step. Steps that don't apply are skipped:

1. **Type**: coding (a lead), hands-on, PR review, ticket, chat or [your own](#your-own-types).
2. **Agent**: skipped when only one agent CLI is installed.
3. **Where**: coding picks a project (or "other folder…" for any directory). PR review asks for the PR URL. Ticket asks for the ticket, then a project. Chat skips this.
4. **Worktree**: when the folder is in a git repo, choose whether the agent gets its own [worktree](#worktrees).
5. **Details**: the first prompt (task, notes or question) and an optional name.

| Key | Action |
|---|---|
| `↑`/`↓` | choose |
| `enter` | next step; starts the session on the last step |
| `esc` | close the folder list, else back a step; cancels on the first step |
| `tab` or `→` / `←` | in the folder step: open the highlighted directory / go up (cursor at end) |
| `tab` | switch between the prompt and name on the last step |

A project's configured agent is used unless you picked one in the agent step.

## Worktrees

A coding, hands-on or ticket agent can run in its own git worktree, so several agents can work on one repo in parallel without sharing a checkout. Use the wizard's worktree step, `agc new --worktree` or `spawn_agent` with `worktree: true`.

The worktree is created at `<repo>-worktrees/<slug>` next to the main checkout, on a new `cockpit/<slug>` branch from the chosen folder's current HEAD. The slug comes from the label, else the session name, else the folder name. If the folder or branch already exists, `-2`, `-3`, ... is appended.

Closing the agent (`:kill`, `agc kill` or `close_agent`) removes its worktree and deletes its branch when it has no uncommitted or untracked changes and no commits that aren't on another local branch. Otherwise both are kept and the result says so. `:clean` does the same for leftover cockpit worktrees with no live agent, in the repos of your projects and of running agents. Remove kept ones by hand once merged:

```sh
git worktree remove ../payments-service-worktrees/refunds
git branch -d cockpit/refunds
```

## Restore

While the dashboard runs, cockpit keeps `~/.local/state/agent-cockpit/snapshot.json` up to date with every agent (agent, directory, window name, label, conversation id, children, paused). An agent leaves it only when cockpit closes it (`:kill`, `agc kill`, `close_agent`), when you dismiss it with `x`, or once it runs again. So after a crash, reboot or tmux restart, every other agent is still there. Whenever a saved agent isn't running, also a child of a running one, a banner offers `R` (or `agc restore`) to bring it back with its children, resuming each conversation:

| Agent | Resume command |
|---|---|
| claude | `claude --resume <id>` |
| codex | `codex resume <id>` |
| opencode | `opencode --standalone --session <id>` |

Restore keeps going when one agent fails and reports which ones did not come back, for example because their folder is gone or they closed right after starting. They stay in the snapshot, and in the banner, until you dismiss them. An agent without a conversation id has nothing to resume, so it isn't offered.

## Projects

A project is a named directory, stored in `~/.config/agent-cockpit/projects.toml`:

```toml
[[project]]
name = "payments"
dir = "~/Development/payments-service"
agent = "claude"   # optional default agent
```

Picking a project in the new-session wizard (or `:new payments`) fills in the directory, window name and agent. Cards for agents running in a project's directory show `◆ <project>`, and `/` matches project names.

## Config

`~/.config/agent-cockpit/config.toml` (optional):

```toml
[notify]
events = ["needs_input", "done"]
desktop = true
tmux = true
command = ""   # sh -c, env: COCKPIT_TITLE, COCKPIT_BODY, COCKPIT_NAME, COCKPIT_STATUS, COCKPIT_MESSAGE, COCKPIT_KIND, COCKPIT_PANE

[claude]
statusline = ""   # your original claude statusLine command, set by agc init

[ui]
icons = true   # Nerd Font icons; set false for plain symbols

[editor]
command = "nvim"   # "" disables the editor pane
width = "50%"

[spawn]
max_depth = 3   # agent tree levels (agent -> child -> grandchild); 0 = no limit
notify_parent = true   # type a line into a claude parent's pane when a child finishes

[budget]
tree_usd = 0   # warn when an agent tree's total cost passes this (USD); 0 = off

[mcp]
cli_fallback = false   # allow `agc tool` even when a policy blocks the MCP server

[recap]
summarize = true   # write a brief per session with claude -p; false = facts only
model = "haiku"
```

Notifications name the agent by its label, project, window or folder (e.g. "✅ billing bug finished", "🙋 payments needs you") and show its last message. "Needs you" notifications are urgent: with a sound on macOS, and on Linux they stay until dismissed. Desktop notifications use `osascript` (or `terminal-notifier` if installed) on macOS and D-Bus / `notify-send` on Linux. They're skipped while you're looking at the agent's pane. When claude ends a turn without running its hooks in the agent's pane, cockpit picks the end up from the session transcript and notifies once. When a tree passes `[budget] tree_usd`, its root card is flagged "⚠ over budget" and you get one notification (again if it later passes a raised budget); agents keep running. The check runs while the dashboard is open.

## Development

`make test` runs the unit tests. `make e2e` runs end-to-end tests that drive the real binary and dashboard against a throwaway tmux server per test (`tmux -L <random>`, temp state and config dirs, a fake `claude` that just sleeps). They never touch your own tmux server and are skipped when tmux is not installed. CI runs both on Linux and macOS.

## Releasing

Push a `v*` tag. The release workflow runs lint and tests, builds macOS and Linux binaries (amd64 / arm64) and publishes them with checksums:

```sh
git tag v0.0.2 && git push origin v0.0.2
```

## License

[GPL-3.0](LICENSE)
