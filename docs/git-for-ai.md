---
title: Git for AI
description: "Turn per-turn agent checkpoints into an operatable history of AI work: cherry-pick a turn, rebase a range, bisect the first bad turn, replay an instruction with another agent, and blame a line back to its instruction."
---

# Git for AI

Checkpoints record every agent turn as a git tree snapshot of the working tree before the turn's edits. Git for AI treats those snapshots as a history you can operate on:

- **Fork** — continue from any history node in a new worktree.
- **Cherry-pick** — take the changes of one turn into another working tree.
- **Rebase** — replay a range of turns on a new base in a new worktree.
- **Bisect** — find the first turn after which a check fails.
- **Replay** — retry a recorded instruction with another agent, from the checkpoint tree.
- **Blame** — find the turn, session and instruction that produced a given line.

Git records how code changed. This records why.

## When to use it

- **An experiment went wrong.** `bisect --cmd "go test ./..."` tells you which turn broke the build.
- **A turn belongs elsewhere.** `cherry-pick` moves one turn's diff to the current branch or pane.
- **Try again with another model.** `replay` restores the tree at a turn and re-runs its original instruction with a fresh agent.
- **Understand legacy code.** `blame` shows the user instruction and session that created a line.

## Usage

```sh
hyla checkpoint ls                               # list snapshots, newest first
hyla checkpoint create --label "before refactor" # manual snapshot
hyla checkpoint restore <id>                     # restore working tree (saves a safety backup)
hyla checkpoint fork <id> --branch exp/alt       # worktree session from a snapshot

hyla checkpoint cherry-pick <id> [--target pane|dir]
hyla checkpoint rebase <to-id> [--from <id>] [--base rev] [--branch name]
hyla checkpoint bisect [--from <id>] [--to <id>] --cmd 'go test ./...' [--timeout 5m]
hyla checkpoint replay <id> [--agent codex] [--prompt "…"] [--branch name]
hyla checkpoint blame internal/daemon/factory.go:154 [--line 154] [--target pane|dir]
```

## How each command works

- **cherry-pick** computes the diff of one checkpoint against its previous checkpoint (or the empty tree), snapshots the target working tree as a safety backup, and applies the diff. `--target` defaults to the current directory; it also takes a pane id.
- **rebase** takes the diff from `--from` (default: the previous checkpoint before `<to>`) to `<to>` and applies it in a new worktree session on `--base` (default `HEAD`). The original branch is not touched.
- **bisect** checks out each checkpoint tree into a temporary directory and runs `--cmd` with `--timeout`. If the newest passes, all pass; if the oldest fails, the first checkpoint is bad. Otherwise it binary-searches for the first bad checkpoint and the last good one.
- **replay** restores the checkpoint tree into a new worktree and starts an agent there. The default prompt is the instruction from the session timeline that led to the checkpoint.
- **blame** reads the current file line and finds the earliest checkpoint in the run where the line already had the same text. It reports the checkpoint ID and decision label, session, pane, agent, and the instruction from the nearest timeline turn.

## Example

```sh
$ hyla checkpoint bisect --cmd "go test ./..." --timeout 5m
cp_4f2a  good  exit 0
cp_8b1c  bad  exit 1
cp_6d90  good  exit 0
cp_7e1f  bad  exit 1
first bad: cp_7e1f (add cache layer); last good: cp_6d90

$ hyla checkpoint rebase cp_7e1f --from cp_6d90 --base main --branch rebase-cache
replayed cp_6d90..cp_7e1f on /path/to/worktree as session wf3c9d1 on branch rebase-cache (2 files)

$ hyla checkpoint blame internal/daemon/factory.go:154
internal/daemon/factory.go:154  Status: "queued",
checkpoint: cp_4f2a  auto checkpoint after turn
session:    wf1a2b3  pane 9d8e7f  agent claude (sess_9c1)
instruction: add a queue status to factory tasks
```

## Notes

- Automatic checkpoints are captured when a session goes from idle to working, before the turn's edits. Manual snapshots use `checkpoint create`.
- Restore and cherry-pick always leave a safety backup checkpoint; use `checkpoint restore <backup>` to undo.
- Checkpoints are per git repository root; `blame` and `bisect` only consider checkpoints of the same repository.
