---
title: Feature Roadmap
description: Ten ideas for what Hyla can become next, and how far each one is built today.
---

# Feature Roadmap

Hyla already has the infrastructure for multi-agent work: Arena, worktrees, Browser, Replay, Merge Queue, Factory, cross-model review, Pocket and the Feishu bot. The ten ideas below explore the next step — redefining how programmers and AI work together.

Each feature is marked with what is built today:

| Mark | Meaning |
| --- | --- |
| **Implemented** | The core of the feature works; minor polish may remain. |
| **Partly implemented** | The foundation is in place; the parts it still lacks are listed. |
| **Not started** | An idea only. |

## Status at a glance

| # | Feature | Status | Where |
| --- | --- | --- | --- |
| 1 | Parallel Universe | Implemented | `hyla arena`, `hyla universe` |
| 2 | Dream Mode | Implemented | `hyla dream` |
| 3 | Speculative Execution | Not started | — |
| 4 | Git for AI | Implemented | `hyla checkpoint`, `hyla handoff`, `hyla review` |
| 5 | Agent Stock Market | Not started | — |
| 6 | Agent Civilization | Not started | — |
| 7 | Living Software | Not started | — |
| 8 | Show Me | Not started | — |
| 9 | Agent Wormhole | Not started | — |
| 10 | Code Evolution | Implemented | `hyla evolve` |

## 1. Parallel Universe

**Status: Implemented**

Write once. Explore every possibility. Let a programmer experience several futures of a product at once. Give a prompt like "redesign this project's home page, give me three completely different approaches"; Hyla starts three agents, each in an isolated worktree, implementing, building and starting the result, then shows the results side by side.

- Clicking in one page (for example, logging in) repeats the same action in the others.
- All versions scroll, type and navigate together.
- Compare performance, memory and test results live.
- Say "I want A's navigation bar, B's layout and C's colour scheme" and an agent synthesizes a fourth version.
- The same idea works for back ends: send the same request to three implementations and compare responses and latency.

**Built today**

- `hyla arena start` runs multiple agents on one prompt in isolated worktrees (`docs/arena.md`).
- `hyla universe start` is an alias of `hyla arena start`.
- `hyla universe preview <id> --cmd '…'` runs a foreground server in each worktree and opens a page with a live preview of each lane side by side.
- "Mirror scroll, clicks and marked searches from the first pane" in that page is the first form of synced actions.
- `hyla universe preview <id> --pane` opens the preview in a Hyla browser pane (split beside the current pane when `HYLA_PANE` is set, else a new session), and `--test` runs the arena check before the page opens.
- Live metrics panel: each lane shows its test result, memory (RSS), latency, changed lines and commits, refreshed every two seconds from `/universe/metrics`.
- Request comparison: the page posts one request (`/universe/request`) to every lane and shows status, latency and body side by side, flagging identical responses.
- `Combine`: the page form (or `hyla universe combine <id> --request "…" [--agent …]`) asks an agent to synthesize a fourth version on branch `arena/<id>/combine` and opens it as a new Hyla session.

## 2. Dream Mode

**Status: Implemented**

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
- All six modes exist; each task runs in a Factory worktree and never merges automatically.
- Morning report: `hyla dream report [id]` starts with `Found: N tasks · N candidates · N clean · N failed` and lists each task; `--pane` opens the report in a Hyla file pane (split beside the current pane or a new session).
- `Review Dreams`: `hyla dream review [id] [--json] [--pane]` shows each task's status, verdict, changed files, lines, commits and branch, plus review and replay commands; `--pane` opens the review in a Hyla file pane.
- Experiment replay: `hyla dream replay <run> [task] [--agent …] [--prompt …]` restarts one experiment in a fresh worktree and splits an original-experiment brief file pane beside it.
- The frog sleeps while a dream runs: it closes its eyes, breathes, drifts off and shows the question it is studying in a thought bubble (`petme`, `proto.State.Dream`).

## 3. Speculative Execution

**Status: Not started**

Inspired by CPU branch prediction. When an agent meets a decision that needs a human, Hyla forks the work and explores multiple answers at once. For example, an agent asks "Redis or in-process cache?": while you're away, Hyla starts the Redis branch, the in-process branch and a hybrid branch; when you come back you choose between finished results with measurements.

- The agent can predict your next request and implement a candidate in the background at low priority.
- When you confirm a direction, it takes over the matching branch.
- Maximum fork depth and a spend cap limit the exploration.
- Permission, payment and deployment steps still wait for explicit approval.

Your decisions can wait. Your agents don't have to.

## 4. Git for AI

**Status: Implemented**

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

- `hyla checkpoint ls|create|restore|fork` — per-turn snapshots of the working tree: restore puts the working tree back, fork opens an isolated worktree session from a checkpoint (`docs/factory.md`).
- `hyla handoff` routes a pane's recent timeline turns, git changes and shared context board to another agent or pane (`docs/pane-collaboration.md`).
- `hyla review` opens an adversarial cross-review split beside a pane.
- `hyla checkpoint cherry-pick <id> [--target pane|dir]` applies the changes of one turn to the target working tree, after a manual safety snapshot.
- `hyla checkpoint rebase <id> [--from <id>] [--base ref] [--branch name]` replays a range of turns on a new base in a new worktree session.
- `hyla checkpoint bisect [--from <id>] [--to <id>] --cmd '…'` runs a check against each checkpoint tree and reports the first bad turn and the last good one.
- `hyla checkpoint replay <id> [--agent …] [--prompt …] [--branch …]` restores the checkpoint tree into a new worktree and starts an agent there (default: the original instruction from the session timeline).
- `hyla checkpoint blame <file>:<line> [--target pane|dir]` reports the turn that introduced the line, its session, pane, agent, decision label and the user instruction.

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
│      │   这个按钮太丑了       │ ←─── circle
│      └───────────────────────┘       │
│                                      │
│    🎙 改成圆角，往左移一点，          │
│       鼠标经过的时候增加阴影。         │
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

Hyla already has the daemon, Remote, Pocket and BeaconTower; this fits those well.

## 10. Code Evolution

**Status: Implemented**

The most technically daring idea: pick a function or module and say "make it as fast as possible while keeping behaviour identical; budget $10, run two hours". Hyla runs a continuous evolution experiment:

```
Generation 0    ████████████████████  1250 ns/op
Generation 1    ████████████████       986 ns/op
Generation 2    ████████████           751 ns/op
Generation 3    ███████████            692 ns/op
Generation 4    ███████                438 ns/op
Generation 5    █████                  312 ns/op

Best candidate: 4.0x faster
Allocations:    12 → 0
Tests:          328/328 passed
Budget:         $7.21 / $10
```

Each generation, agents propose optimizations independently, benchmarks run automatically, fixed tests and differential tests check behaviour, regressing or misbehaving candidates are dropped, and the next generation inherits the best findings. The full experiment history and reviewable patches are kept.

Goals can also be lowest memory, smallest binary, fastest startup, lowest CPU, fewest network requests or lowest P99 latency.

```sh
hyla evolve ./internal/daemon \
  --bench BenchmarkDispatch \
  --goal latency \
  --budget 10 \
  --duration 2h
```

**Built today**

- `hyla evolve [./pkg] --bench BenchmarkName [--goal latency|bytes|allocs] [--generations 3] [--duration 30m] [--agent '…'] [--out dir] [--json]`
- Each generation asks an agent to improve the best patch so far, measures three samples of one top-level benchmark, and keeps the best patch as `best.patch` with a `report.json` history. The package tests must pass. The patch is never applied automatically.
- `--budget <usd>` stops the run when the spent cost reaches the budget; `--price <usd per 1M tokens>` converts token counts, and Claude `total_cost_usd` output is used directly. `--duration` also stops the run.
- `--agents 'agent1;;agent2'` runs several proposers in parallel each generation and keeps the lowest median from the same baseline.
- Every candidate is checked against the baseline: the package tests must pass with `-race`, and every `go test -json` outcome must match the baseline (differential check). `--fuzz <FuzzName> [--fuzztime 10s]` runs a fuzz target on each candidate.
- `--goal binary` minimizes the compiled package test binary size, beside `latency`, `bytes` and `allocs`.

## Priority

The table below is the original list's subjective ranking of the ideas, with implementation difficulty for a first usable version.

| Feature | Impact | Usefulness | Difficulty |
| --- | :---: | :---: | :---: |
| Parallel Universe | ★★★★★ | ★★★★★ | Medium |
| Dream Mode | ★★★★★ | ★★★★ | Medium |
| Speculative Execution | ★★★★★ | ★★★★★ | Medium–High |
| Git for AI | ★★★★ | ★★★★★ | High |
| Agent Stock Market | ★★★★ | ★★★★ | Medium |
| Agent Civilization | ★★★★★ | ★★★★ | High |
| Living Software | ★★★★★ | ★★★★★ | High |
| Show Me | ★★★★★ | ★★★★★ | Medium–High |
| Agent Wormhole | ★★★★ | ★★★★ | High |
| Code Evolution | ★★★★★ | ★★★★★ | Medium |

The three to bet on: **Parallel Universe**, **Code Evolution**, **Dream Mode** — which are now built and share one theme. Together they suggest Hyla 4.0: *Explore the possibilities.* By day you explore different futures of software with AI; by night the AI keeps hunting for ways to make the software better.
