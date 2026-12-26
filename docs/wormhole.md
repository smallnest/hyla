---
title: Agent Wormhole
description: Move Git history, staged and unstaged edits and optional task context to another machine using a private directory.
---

# Agent Wormhole

These instructions describe the current source tree. Check your installed version with `hyla help wormhole`.

Use Wormhole to continue a task in a new checkout. To keep working in the original session over SSH, see [Remote](./remote.md).

## Pack on the source machine

Save open buffers and pause writers. From the project root, choose a new directory outside the repository. The source session keeps running.

```sh
hyla wormhole pack ../transfer --repo . --from "$HYLA_PANE" --task "Finish the login test"
```

Omit `--from` to leave out the timeline. To use a different pane, find its ID with `hyla ls`. Without `--repo`, Hyla uses the selected pane’s directory or the current directory.

| File | Contents |
| --- | --- |
| `head.bundle` | Git history reachable from HEAD |
| `index.patch` | Staged changes |
| `work.patch` | Unstaged changes and non-ignored untracked files |
| `context.json` | Branch, revision, task and optional top-level timeline turns |

Inspect all four files. History, patches and prompts can contain secrets. Transfer the entire directory yourself over a secure channel to a trusted machine. The package is not encrypted.

## Restore and verify

Choose a new directory on the destination. Use Git on both machines.

```sh
hyla wormhole open ./transfer ./new-project
git -C ./new-project status --short
git -C ./new-project diff --cached --stat
git -C ./new-project diff --stat
```

To launch a fresh agent during import, append `--agent claude` to the open command. The agent reads `.git/hyla-context.json`. Restore dependencies, local settings and submodule worktrees separately. Check Git remotes before pushing. This workflow does not move a live process or sign you in.
