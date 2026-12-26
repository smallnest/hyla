---
title: Hyla Swarm
description: Coordinate multiple coding agents in sibling panes with the current agent as coordinator, inspired by Antigravity /swarm.
---

# Hyla Swarm

Hyla Swarm brings Antigravity's `/swarm` orchestration model directly to Hyla's terminal panes. Your **current coding agent (`$HYLA_PANE`) stays the coordinator**, spawning heterogeneous coding agents (`claude`, `codex`, `agy`, `opencode`, `pi`, `pigo`) into sibling panes to take on distinct roles over a shared, sequenced `#seq` message board.

## Desktop board

Open **Session → Swarm Board** or run `hyla do swarm.open`. Each active group shows its goal, members, roles and up to 50 recent posts. Refresh to see new messages. Post writes as the user. Workers post from their own panes with `hyla swarm post`.

## When to use it

- **Role-based parallel work.** Keep one agent coordinating architecture while others handle backend, frontend, docs, and verification in parallel panes.
- **Cross-model collaboration.** Mix agents and models per role (for example Claude Code for API design, Codex for implementation, Antigravity for verification).
- **Safe concurrent edits.** Assign `--files` to auto-register path claims on shared checkouts, or pass `--workspace worktree` to isolate a worker in its own linked git worktree.

## How it works

1. **Coordinator anchored at `$HYLA_PANE`.** `hyla swarm init` (or the first `hyla swarm add`) registers your current pane as `@coordinator`. Finishing or closing a swarm never closes your coordinator pane.
2. **Sibling panes & standalone briefs.** Each `hyla swarm add` writes a standalone Markdown brief (swarm goal, role, teammates, claimed files, channels, branch, collaboration commands, and a handoff section for cross-agent `--fork`) and opens a tiled pane beside the coordinator (first worker splits right; subsequent workers stack down). Worker panes start with `HYLA_SWARM`, `HYLA_SWARM_MEMBER` and `HYLA_SWARM_ROLE` set, so `hyla swarm` commands run there default to that swarm and member.
3. **Sequenced `#seq` message board.** Workers and the coordinator communicate with `@mention` routing and optional `#channel` scoping via `hyla swarm post`, `hyla swarm send`, `hyla swarm board`, and blocking `hyla swarm wait`. The coordinator sees every channel; a worker sees the main board, its `--channels`, and posts that `@mention` it, while `--all-channels` shows everything.
4. **Incremental hook delivery.** With the hooks from `hyla skill setup`, the `SessionStart` hook injects the swarm roster and unread board messages, and Claude Code's `UserPromptSubmit` hook injects new unread posts before each prompt. Other agents check with `hyla swarm board --unread` without polling.
5. **Stall detection.** `hyla swarm status`, `hyla swarm wait`, `hyla swarm board` and `hyla swarm overview` surface Antigravity-style stall diagnostics (`unread_coordinator`, `unanswered_mention`, `exited_silent`, `all_idle`) whenever no live member is working.

## Usage

### Invoke with the `/pane-swarm` skill

Run `hyla skill setup` once to install both the `hyla` skill and the standalone `/pane-swarm` skill (`~/.claude/skills/pane-swarm` and `~/.agents/skills/pane-swarm`, named to avoid colliding with coding agents' built-in `/swarm` commands). Inside any Hyla pane, type `/pane-swarm <task>` in Claude Code, Codex, Antigravity, OpenCode, Pi, or Pigo to have the current agent initialize a swarm, spawn role panes, coordinate over the `#seq` board, integrate results, and clean up.

Inspect the bundled skill at any time with:

```sh
hyla skill show pane-swarm
```

### Drive from the CLI

```sh
# Start a swarm led by the current agent pane
hyla swarm init "Auth Migration" --goal "Move sessions to JWT with tests"

# Spawn role workers in sibling panes (mixed agents, claims, or worktrees)
hyla swarm add api --role "Backend Engineer" --agent claude --files "internal/auth/*" \
  "Implement JWT signing and middleware"
hyla swarm add ui --role "Frontend Engineer" --agent codex --workspace worktree \
  "Update login flow to store tokens"
hyla swarm add qa --role "Verifier" --agent agy --channels qa \
  "Run go test ./... and report failures"

# Shard identical role workers across slices
hyla swarm add fix --role "Bug Fixer" --agent codex --tasks "parser,lexer,codegen" \
  "Fix edge cases in your assigned package"

# Monitor, coordinate, and inspect
hyla swarm status
hyla swarm wait --mentions --timeout 20m
hyla swarm board --unread
hyla swarm send api "Switch access token expiry to 15m"
hyla swarm overview --open

# Clean up workers (keeps your coordinator pane open)
hyla swarm kill qa
hyla swarm done "Auth migration implemented and verified"
```

## Key flags

Every subcommand except `init` and `ls` accepts `--swarm <id>`; inside a worker pane they default to `$HYLA_SWARM`. `post`, `send`, `board`, `wait` and `kill` accept `--as <member>` to override the caller.

| Command | Highlights |
| --- | --- |
| `init` | `[title…]`, `--goal text`, `--role role`; idempotent on the active swarm of the same pane |
| `add` | `--role`, `--agent`, `--model`, `--workspace inherit\|worktree` (`worktree` uses branch `swarm/<id>/<name>`), `--base`, `--fork <member>`, `--files`, `--channels`, `--direction`, `--anchor`, `--count N`, `--tasks a,b`, `-- <cmd…>` |
| `status` / `ls` | `status [id] [--json]` shows roster, board head and stall state; `ls [--all] [--json]` lists active (or all) swarms |
| `board` | `--since N`, `--unread`, `--channel c`, `--all-channels`, `--mentions`, `--peek`, `--limit N`, `--json`, `--as <member>` |
| `post` / `send` | `--to <member>`, `--channel c`, `--wake` (`send` always sets `--wake` and `@worker`; never interrupts a `working` pane or types into `@coordinator`) |
| `wait` | `--since N`, `--mentions`, `--channel c`, `--worker <name>`, `--idle`, `-t <dur>` / `--timeout <dur>`, `--json` |
| `title` | `[--goal text] <title…>` |
| `overview` | `--open` opens or reuses a Markdown file pane showing roster, stall state, and recent board posts |
| `kill` / `done` / `close` | `--remove-worktree` (`kill`), `--remove-worktrees` (`done`, `close`), `--force`, `--keep-panes` (`done` only) |
