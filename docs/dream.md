---
title: Dream Mode
description: Let Hyla find, try and verify its own improvements overnight in isolated worktrees. Read the morning report, review every dream, and replay an experiment beside its record.
---

# Dream Mode

While you sleep, Hyla finds problems worth solving. Factory needs an issue from you; Dream Mode picks its own tasks from the project, works in isolated worktrees, and leaves a morning report. Nothing merges or publishes by default.

## When to use it

- **Overnight improvement.** Start a dream before you leave and read the report in the morning.
- **Testing and quality passes.** Fill missing tests, chase flaky failures, or hunt edge cases.
- **Safe exploration.** Each task gets its own worktree and branch. You decide what to keep.

## Modes

| Mode | Goal |
| --- | --- |
| `performance` | Find bottlenecks, benchmark and optimize. |
| `quality` | Find defects and edge cases. |
| `testing` | Fill in missing tests and hunt flaky failures. |
| `architecture` | Explore simpler designs. |
| `feature` | Prototype a new feature from the current state. |
| `wild` | Try a creative idea nobody thought of yet. |

## How it works

Each task runs an agent in a Factory worktree with per-task limits: minutes, output size and repeated errors. An optional `--cmd` check verifies the result. Every task ends in one of three verdicts:

- **candidate** — the agent changed files (and the check passed, if one was set).
- **clean** — nothing needed changing.
- **failed** — the agent failed or the check failed.

While a dream is running, the frog on Hyla's edge sleeps. It closes its eyes, breathes slowly, and shows the question it is studying in a thought bubble.

## Morning report and Review Dreams

```sh
hyla dream report [run-id]        # default: the latest run
hyla dream report --pane          # open the report in a Hyla file pane
hyla dream review [run-id]        # Review Dreams: per-task verdict and changed files
hyla dream review --pane          # same, in a file pane
hyla dream review --json          # machine-readable output
```

The morning report starts with a summary line:

```text
Found: 6 tasks · 2 candidates · 3 clean · 1 failed
```

Each candidate row shows its changed files, added and removed lines, and commits. `review` adds the exact commands to inspect a diff and to replay the task. `--pane` writes the report to `<user cache>/hyla/dreams/` and opens it as a file pane. When `HYLA_PANE` is set, the pane splits beside your current pane; otherwise it opens in a new session.

## Replaying an experiment

```sh
hyla dream replay <run-id> [task|index] [--agent name] [--prompt text] [--focus]
```

Replay reruns one dream task in a fresh worktree with the agent of your choice (default: the original agent and prompt). It also opens a brief file pane with the original experiment's record: task, status, error, changed files and the prompt. Use this to retry a task with another model.

## Example

```sh
hyla dream start --modes quality,testing --cmd "go test ./..." --max-minutes 45
hyla dream ls
hyla dream report --pane
hyla dream review
hyla dream replay <run-id> 2 --agent codex --focus
```

The review table looks like this:

```text
Review Dreams · fac_1a2b · done
#  TASK                                  STATUS        VERDICT    FILES  +LINES  -LINES  COMMITS  BRANCH
1  add missing edge-case tests           check passed  candidate  2      +48     -3      1        dream/1
2  fix flaky TestSyncOrder               check passed  clean      0      +0      -0      0        dream/2
```

`review` then prints the changed files and the review and replay commands for each candidate.
