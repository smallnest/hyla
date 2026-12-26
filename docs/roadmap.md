---
title: Feature Roadmap
description: Four ideas for what Hyla can become next, and how far each one is built today.
---

# Feature Roadmap

[AI Workspace](./agents.md) · Press Cmd/Ctrl+Shift+I and type “compare three search designs”. Copy the suggested prompt into your agent. These examples follow the current source.

Each feature is marked with what is built today:

| Mark | Meaning |
| --- | --- |
| **Implemented** | The core of the feature works; minor polish may remain. |
| **Partly implemented** | The foundation is in place; the parts it still lacks are listed. |
| **Not started** | An idea only. |

## Status at a glance

| # | Feature | Status | Where |
| --- | --- | --- | --- |
| 1 | Parallel Universe | Partly implemented | `hyla arena`, `hyla universe` · [docs](./universe.md) |
| 2 | Dream Mode | Partly implemented | `hyla dream` · [docs](./dream.md) |
| 3 | Agent Wormhole | Partly implemented | `hyla wormhole` · [Agent Wormhole](./wormhole.md) |
| 4 | Hyla Swarm | Implemented | `hyla swarm` · [docs](./swarm.md) |

## 1. Parallel Universe

**Status: Partly implemented**

Write once. Explore every possibility. Let a programmer experience several futures of a product at once. Give a prompt like "redesign this project's home page, give me three completely different approaches"; Hyla starts three agents, each in an isolated worktree, implementing, building and starting the result, then shows the results side by side.

- Clicking in one page (for example, logging in) repeats the same action in the others.
- All versions scroll, type and navigate together.
- Compare performance, memory and test results live.
- Say "I want A's navigation bar, B's layout and C's colour scheme" and an agent synthesizes a fourth version.
- The same idea works for back ends: send the same request to three implementations and compare responses and latency.

**Built today**

- `hyla arena start` runs multiple agents on one prompt in isolated worktrees ([Arena](./arena.md)).
- `hyla universe start` is an alias of `hyla arena start` ([Parallel Universe](./universe.md)).
- `hyla universe preview <id> [--cmd '…']` runs a foreground server in each worktree and opens a page with a live preview of each lane side by side. Without `--cmd` the dev command is read from the worktree (`package.json`, `deno.json`, `Makefile`, Django, Cargo, Go, or a lone `index.html`), and the reserved port reaches it in `PORT` and `HOST`.
- "Mirror scroll, clicks, typing and navigation from the first pane" in that page syncs scroll ratio, clicks on unique `button`/`a[href]` controls, eligible form fields by id, name or DOM path (with focus), and the route each pane moves to, `pushState` included.
- `hyla universe preview <id> --cmd '…' --pane` opens the preview in a Hyla browser pane (split beside the current pane when `HYLA_PANE` is set, else a new session). An arena's existing `--test` command runs automatically when no lane has a check result yet; `--test "<cmd>"` runs a check command explicitly.
- Live metrics panel: each lane shows its test result, memory (RSS), latency, changed lines and commits, refreshed every two seconds from `/universe/metrics`.
- Request comparison: the page posts one request (`/universe/request`) to every lane and shows status, latency and body side by side, flagging identical responses.
- `Combine`: the page form (or `hyla universe combine <id> "…" [--agent …]`) asks an agent to synthesize a fourth version on branch `arena/<id>/combine` and opens it as a new Hyla session.

## 2. Dream Mode

**Status: Partly implemented**

While you sleep, Hyla finds problems worth solving. Where Factory needs an Issue from you, Dream Mode picks its own tasks, works in isolation, and leaves a morning report.

Mode goals:

| Mode | Goal |
| --- | --- |
| Performance | Find bottlenecks, benchmark and optimize. |
| Quality | Find defects and edge cases. |
| Testing | Fill in missing tests and hunt flaky failures. |
| Architecture | Explore simpler designs. |
| Feature | Prototype a new feature from the project's current state. |
| Wild | Try a creative idea nobody thought of yet. |

All experiments run in isolated environments with token, time and resource budgets. Nothing merges or publishes by default. The frog on Hyla's edge can even sleep at night with the question it studies above its head.

**Built today**

- `hyla dream start [--at HH:MM] [--max-tokens N] [--max-cost-usd N] [--repo dir] [--agent claude] [--modes quality,testing] [--cmd check] [--max-minutes 45] [--max-parallel 1] [--max-output-kb 4096] [--max-repeat-errors 5] [--max-memory-mb N] [--max-cpu-percent N] [--dry-run] [--json]`
- `hyla dream ls`, `hyla dream report [id]`, `hyla dream stop <id>`.
- All six modes exist; each task runs in a Factory worktree and never merges automatically ([Dream Mode](./dream.md), [Factory](./factory.md)).
- Morning report: `hyla dream report [id]` starts with `Found: N tasks · N candidates · N clean · N failed` and lists each task; `--pane` opens the report in a Hyla file pane (split beside the current pane or a new session).
- `Review Dreams`: `hyla dream review [id] [--json] [--pane]` shows each task's status, verdict, changed files, lines, commits and branch, plus review and replay commands; `--pane` opens the review table in a Hyla file pane.
- Experiment replay: `hyla dream replay <run> [task] [--agent …] [--prompt …]` restarts one experiment in a fresh worktree and splits an original-experiment brief file pane beside it.
- The frog sleeps while a dream runs: it closes its eyes, breathes, drifts off and shows the question it is studying in a thought bubble (`petme`, `proto.State.Dream`).
- Resource caps: `--max-memory-mb N` and `--max-cpu-percent N` trip a task whose process tree passes the cap, as the minute and output limits do.

- Use `hyla dream start --at 23:00 --max-tokens 80000 --max-cost-usd 2` to queue one run for the next local 23:00. Keep the daemon running. Cancel with `hyla dream stop <id>`. Each Claude task has its own budget. Claude enforces the dollar limit. Hyla checks reported input, output and cache tokens after messages, so the final message can exceed the token budget. Open **Session → Review Dreams** to see task states, branches, reported usage and replay actions.

## 3. Agent Wormhole

**Status: Partly implemented**

Run `hyla wormhole pack ../transfer --from <pane> --task "Continue the review"`. Inspect the private directory, then transfer it securely. It includes HEAD history, staged and unstaged changes, non-ignored untracked files and selected timeline turns. Omit `--from` to skip the timeline. On the target, run `hyla wormhole open ./transfer ./new-project` in a trusted environment. Add `--agent claude` to start a fresh session with the context. The source stays running. Submodule working trees, credentials and running processes are not migrated separately.

**Future direction**

Move a running coding task from one machine to another by dragging it:

```
 MacBook Pro                Linux Server
┌──────────────┐           ┌──────────────┐
│  Claude Code │ ────────► │  Claude Code │
│  Project     │           │  Project     │
│  Context     │           │  Context     │
│  Changes     │           │  Changes     │
└──────────────┘           └──────────────┘
```

Typical cases: the laptop is running out of battery, move the task to a server; write code on a Mac and verify on Windows; build or test locally, offload to a remote machine; continue the same task from home on another computer. A first version moves git state, uncommitted changes, task context and resumable session history, then restarts the agent on the target.

Hyla already has the daemon, [Remote](./remote.md), [Pocket](./pocket.md), [BeaconTower](./beacontower.md) and [Sync](./sync.md); this fits those well.

## 4. Hyla Swarm

**Status: Implemented**

Built on Antigravity's `/swarm` orchestration model, Hyla Swarm keeps your **current coding agent (`$HYLA_PANE`) as `@coordinator`** and spawns heterogeneous coding agents (`claude`, `codex`, `agy`, `opencode`, `pi`, `pigo`) into sibling panes to execute distinct roles over a shared `#seq` message board ([Hyla Swarm](./swarm.md)).

**Built today**

- `hyla swarm init [title…] [--goal text] [--role role]` anchors the current pane as `@coordinator` (idempotent; auto-initialized on the first `add`).
- Built-in `/pane-swarm` skill (`~/.claude/skills/pane-swarm`, `~/.agents/skills/pane-swarm`), installed and kept in sync by `hyla skill setup`, inspectable via `hyla skill show pane-swarm`.
- `hyla swarm add <name> [--role …] [--agent …] [--model …] [--workspace inherit|worktree] [--base ref] [--fork member] [--files a,b] [--channels c1,c2] [--direction …] [--anchor …] [--count N | --tasks a,b] <brief…>` tiles sibling panes, writes standalone worker briefs, injects `HYLA_SWARM`/`HYLA_SWARM_MEMBER`/`HYLA_SWARM_ROLE`, registers path claims on shared checkouts, isolates workers in git worktrees when requested, and falls back to structured handoff briefs for cross-agent forks.
- Sequenced `#seq` board with `@mention` routing and `#channel` scoping: `hyla swarm post`, `hyla swarm send` (wakes idle non-coordinator worker panes safely), `hyla swarm board [--unread|--mentions|--channel|--peek]`, and blocking `hyla swarm wait [--mentions|--worker|--idle]`.
- Antigravity-style stall detection (`unread_coordinator`, `unanswered_mention`, `exited_silent`, `all_idle`) in `hyla swarm status`, `wait`, and `overview`.
- `hyla swarm overview [--open]` renders Markdown roster/board status and opens or reuses a file pane; `SessionStart` hooks (and Claude Code's `UserPromptSubmit` hook) inject roster and unread swarm posts incrementally.
- Helper-scoped permissions: workers may add helpers and kill only their own helpers; `done` and `close` clean up workers while keeping the coordinator pane alive.

- **Session → Swarm Board** lists active groups, members and recent messages. Refresh to load new posts or post directly from the board.

## Priority

The table below keeps the original subjective ranking of the ideas, alongside current status and implementation difficulty for a first usable version.

| # | Feature | Status | Impact | Usefulness | Difficulty |
| --- | --- | --- | :---: | :---: | :---: |
| 1 | Parallel Universe | Partly implemented | ★★★★★ | ★★★★★ | Medium |
| 2 | Dream Mode | Partly implemented | ★★★★★ | ★★★★ | Medium |
| 3 | Agent Wormhole | Partly implemented | ★★★★ | ★★★★ | High |
| 4 | Hyla Swarm | Implemented | ★★★★★ | ★★★★★ | Medium |

> # Hyla 4.0 — Explore the possibilities.
>
> By day you explore different futures of software with AI; by night the AI keeps hunting for ways to make the software better.

The [Hyla skill](./agents.md) covers all four workflows, and each has a standalone guide, so `/universe`, `/dream`, `/wormhole` and `/pane-swarm` work on their own. Check available commands with `hyla skill show hyla`.

### What's next

Remaining work includes idle detection, automatic preview builds for projects with custom build steps, and direct host-to-host transfer.
