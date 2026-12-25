---
title: Feature Roadmap
description: Nine ideas for what Hyla can become next, and how far each one is built today.
---

# Feature Roadmap

Hyla already has the infrastructure for multi-agent work: Arena, worktrees, Browser, Replay, Merge Queue, Factory, cross-model review, Pocket and the Feishu bot. The nine ideas below explore the next step — redefining how programmers and AI work together.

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
| 3 | Speculative Execution | Not started | — |
| 4 | Git for AI | Partly implemented | `hyla checkpoint`, `hyla handoff`, `hyla review` · [docs](./git-for-ai.md) |
| 5 | Agent Stock Market | Not started | — |
| 6 | Agent Civilization | Not started | — |
| 7 | Living Software | Not started | — |
| 8 | Show Me | Not started | — |
| 9 | Agent Wormhole | Not started | — |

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
- `hyla universe preview <id> --cmd '…'` runs a foreground server in each worktree and opens a page with a live preview of each lane side by side.
- "Mirror scroll, clicks and marked searches from the first pane" in that page is the first form of synced actions.
- `hyla universe preview <id> --cmd '…' --pane` opens the preview in a Hyla browser pane (split beside the current pane when `HYLA_PANE` is set, else a new session). An arena's existing `--test` command runs automatically when no lane has a check result yet; `--test "<cmd>"` runs a check command explicitly.
- Live metrics panel: each lane shows its test result, memory (RSS), latency, changed lines and commits, refreshed every two seconds from `/universe/metrics`.
- Request comparison: the page posts one request (`/universe/request`) to every lane and shows status, latency and body side by side, flagging identical responses.
- `Combine`: the page form (or `hyla universe combine <id> "…" [--agent …]`) asks an agent to synthesize a fourth version on branch `arena/<id>/combine` and opens it as a new Hyla session.

**Not yet built**

- General form-input sync (for example, typing into login fields) and SPA/URL navigation sync; mirroring currently covers scroll ratio, clicks on unique `button`/`a[href]` controls, and opt-in `input[type="search"][data-hyla-sync][id]`.
- Auto-detecting build and start commands so preview can run without `--cmd`.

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

- `hyla dream start [--repo dir] [--agent claude] [--modes quality,testing] [--cmd check] [--max-minutes 45] [--max-parallel 1] [--max-output-kb 4096] [--max-repeat-errors 5] [--dry-run] [--json]`
- `hyla dream ls`, `hyla dream report [id]`, `hyla dream stop <id>`.
- All six modes exist; each task runs in a Factory worktree and never merges automatically ([Dream Mode](./dream.md), [Factory](./factory.md)).
- Morning report: `hyla dream report [id]` starts with `Found: N tasks · N candidates · N clean · N failed` and lists each task; `--pane` opens the report in a Hyla file pane (split beside the current pane or a new session).
- `Review Dreams`: `hyla dream review [id] [--json] [--pane]` shows each task's status, verdict, changed files, lines, commits and branch, plus review and replay commands; `--pane` opens the review table in a Hyla file pane.
- Experiment replay: `hyla dream replay <run> [task] [--agent …] [--prompt …]` restarts one experiment in a fresh worktree and splits an original-experiment brief file pane beside it.
- The frog sleeps while a dream runs: it closes its eyes, breathes, drifts off and shows the question it is studying in a thought bubble (`petme`, `proto.State.Dream`).

**Not yet built**

- Token/dollar budgets and CPU/memory caps (limits currently cover minutes, output KB, concurrency, and repeated errors).
- Overnight or idle-time automatic scheduling.
- A dedicated desktop review UI beyond the file pane and the sleeping frog.

## 3. Speculative Execution

**Status: Not started**

Inspired by CPU branch prediction. When an agent meets a decision that needs a human, Hyla forks the work and explores multiple answers at once. For example, an agent asks "Redis or in-process cache?": while you're away, Hyla starts the Redis branch, the in-process branch and a hybrid branch; when you come back you choose between finished results with measurements.

- The agent can predict your next request and implement a candidate in the background at low priority.
- When you confirm a direction, it takes over the matching branch.
- Maximum fork depth and a spend cap limit the exploration.
- Permission, payment and deployment steps still wait for explicit approval.

Your decisions can wait. Your agents don't have to.

## 4. Git for AI

**Status: Partly implemented**

Hyla's Checkpoints grow into a complete history of AI work: every AI coding session organized as a tree you can operate on.

```
● Start implementing user authentication
│
├── ● Claude implements JWT
│   ├── ● Add refresh mechanism
│   │   └── ● Tests fail
│   └── ● Switch to short-lived tokens
│       └── ● Tests pass
│
└── ● Codex implements sessions
    ├── ● Redis storage
    └── ● SQLite storage
        └── ★ Current version
```

Support for:

- **Fork** — continue from any history node.
- **Cherry-pick** — pick the changes of one agent turn.
- **Rebase** — replay a segment of work on a new base.
- **Bisect** — find which turn introduced a bug.
- **Replay** — retry a historical task with another model.
- **Blame** — click a line of code to see the user instruction, agent session and decision that produced it.

Git records how code changed. This records why.

**Built today**

- `hyla checkpoint ls|create|restore|fork` — per-turn snapshots of the working tree: restore puts the working tree back, fork opens an isolated worktree session from a checkpoint ([Git for AI](./git-for-ai.md), [Factory](./factory.md)).
- `hyla handoff` routes a pane's recent timeline turns, git changes and shared context board to another agent or pane ([Pane Collaboration](./pane-collaboration.md)).
- `hyla review` opens an adversarial cross-review split beside a pane.
- `hyla checkpoint cherry-pick <id> [--target pane|dir]` applies the changes of one turn to the target working tree, after a manual safety snapshot.
- `hyla checkpoint rebase <id> [--from <id>] [--base ref] [--branch name]` replays a range of turns on a new base in a new worktree session.
- `hyla checkpoint bisect [--from <id>] [--to <id>] --cmd '…'` runs a check against each checkpoint tree and reports the first bad turn and the last good one.
- `hyla checkpoint replay <id> [--agent …] [--prompt …] [--branch …]` restores the checkpoint tree into a new worktree and starts an agent there (default: the original instruction from the session timeline).
- `hyla checkpoint blame <file>:<line> [--target pane|dir]` reports the turn that introduced the line, its session, pane, agent, decision label and the user instruction.

**Not yet built**

- Desktop UI for `cherry-pick`, `rebase`, `bisect`, `replay`, and `blame` (the checkpoint dialog currently covers list, create, restore, and fork).
- Visual branching tree view and clickable in-editor Blame.
- A persistent parent-linked DAG (checkpoints are currently stored as a flat in-memory list).
- Turn-by-turn rebase replay (rebase currently applies a single squashed diff).
- Line-shift-tolerant Blame (currently matches exact line text at the same line number).

## 5. Agent Stock Market

**Status: Not started**

A capability profile built from your project's real history: which model handles which task best.

| Task | Claude | Codex | OpenCode | Pigo |
| --- | ---: | ---: | ---: | ---: |
| Go concurrency | 89% | 96% | 78% | 85% |
| Front-end design | 94% | 82% | 85% | 76% |
| Refactoring | 91% | 95% | 80% | 87% |
| Documentation | 97% | 88% | 91% | 85% |
| Average cost | $2.31 | $1.87 | $0.63 | $0.42 |

Then you type `hyla solve "fix the daemon's occasional deadlock"` and Hyla picks an agent from the task's features, historical success rate, quota, cost and time. Strategies: fastest, cheapest, highest success rate, best overall, or cost-no-object. Evidence comes from test results, whether you accepted the change, later rework and rollbacks, with task difficulty and sample size separated.

## 6. Agent Civilization

**Status: Not started**

Let multiple agents work like a real development team. Say "add a plugin system to this project" and Hyla creates a temporary team: a tech lead, an architect, a developer, a tester and a reviewer, on a shared board.

- Agents can start technical discussions and request an interface from another agent.
- They negotiate scope and interface contracts, and reorder tasks when a dependency appears.
- Disagreements become experiments; questions that truly need a human go to you.
- The whole process can be watched like a real-time strategy game, with each agent's status, dependencies and results shown live.
- An agent meeting room lets you listen in, chime in and decide.

Existing building blocks: `hyla handoff`, the shared context board, cross-review ([Pane Collaboration](./pane-collaboration.md)), and [Subagents](./subagents.md).

## 7. Living Software

**Status: Not started**

Connect the development environment, the test environment and authorized production logs.

```
Production error
     ↓
Hyla gets the redacted error
     ↓
Creates an isolated reproduction environment
     ↓
Writes a failing test that reproduces it
     ↓
Several agents try to fix it
     ↓
Verifies the fix and regression tests
     ↓
Produces a candidate patch
     ↓
Notifies you on your phone for review
```

"🐸 Hyla found a problem introduced yesterday. Located at commit a71c3f2, wrote a stable reproduction test, finished the fix, all 328 tests pass. [View reproduction] [View patch] [Create PR]"

Production stays read-only; releases are still authorized by a human.

## 8. Show Me

**Status: Not started**

Press a shortcut and draw a region on screen, then say what you want:

```
┌──────────────────────────────────────┐
│      ┌───────────────────────┐       │
│      │ This button is ugly   │ ←─── circle
│      └───────────────────────┘       │
│                                      │
│    🎙 Round the corners, nudge it    │
│       left, and add a hover shadow.  │
└──────────────────────────────────────┘
```

Hyla captures the region and related UI information, locates the DOM, component or source in it, hands screenshot, annotation and request to an agent, applies the change with hot reload, and shows the before and after in place. Recording a sequence of actions ("see, I click here, then here, and the app hangs; fix it") gives the agent the action log, logs and screenshots to write a regression test. For native GUI projects like Hyla itself, MyGo's debug info can map UI elements back to source.

## 9. Agent Wormhole

**Status: Not started**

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

## Priority

The table below keeps the original subjective ranking of the nine ideas, alongside current status and implementation difficulty for a first usable version.

| # | Feature | Status | Impact | Usefulness | Difficulty |
| --- | --- | --- | :---: | :---: | :---: |
| 1 | Parallel Universe | Partly implemented | ★★★★★ | ★★★★★ | Medium |
| 2 | Dream Mode | Partly implemented | ★★★★★ | ★★★★ | Medium |
| 3 | Speculative Execution | Not started | ★★★★★ | ★★★★★ | Medium–High |
| 4 | Git for AI | Partly implemented | ★★★★ | ★★★★★ | High |
| 5 | Agent Stock Market | Not started | ★★★★ | ★★★★ | Medium |
| 6 | Agent Civilization | Not started | ★★★★★ | ★★★★ | High |
| 7 | Living Software | Not started | ★★★★★ | ★★★★★ | High |
| 8 | Show Me | Not started | ★★★★★ | ★★★★★ | Medium–High |
| 9 | Agent Wormhole | Not started | ★★★★ | ★★★★ | High |

> # Hyla 4.0 — Explore the possibilities.
>
> By day you explore different futures of software with AI; by night the AI keeps hunting for ways to make the software better.

The CLI foundations of **Parallel Universe**, **Dream Mode**, and **Git for AI** are now in place.

### What's next

- **Deepen the three shipped foundations:** add desktop UI for Git for AI, token budgets and idle scheduling for Dream Mode, and general form and navigation sync for Parallel Universe.
- **Highest-leverage unstarted bets:** **Agent Stock Market (#5)** (builds directly on Arena and Dream outcome and cost telemetry) and **Agent Wormhole (#9)** (builds directly on the daemon, Remote, Pocket, BeaconTower, and Sync), followed by **Speculative Execution (#3)**.
- **Longer horizon:** **Agent Civilization (#6)**, **Living Software (#7)**, and **Show Me (#8)** require broader orchestration, external observability, or OS-level UI integration.
