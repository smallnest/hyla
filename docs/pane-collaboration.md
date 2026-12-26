---
title: Working Across Panes
description: Five ways coding agents and shells interact across panes in Hyla — handoffs, the shared context board, forks, cross-reviews, and CLI / path claims.
---

# Working Across Panes

When you split a session across several coding agents — for example, Claude Code designing an interface on the left while Codex implements it on the right — each pane still keeps its own private conversation and terminal process by default. Hyla does not blindly merge transcripts across panes (which wastes tokens and confuses models). Instead, it gives you **five intentional ways** for panes to exchange context, coordinate edits, and drive each other.

| Mode | Best for | Cross-model? | Shortcut | CLI |
| --- | --- | --- | --- | --- |
| **1. Cross-Pane Handoff** | Passing recent turns, git state, and goals to another agent | Yes | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>X</kbd> / <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>X</kbd> | `hyla handoff` |
| **2. Session Context Board** | Keeping sibling panes aligned on contracts and decisions | Yes | <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>I</kbd> (Info view) | `hyla context` |
| **3. Fork Agent Session** | Branching the exact same conversation onto a new track | Same agent | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>F</kbd> | — |
| **4. Cross-Review** | Read-only adversarial review of diffs by another agent | Yes | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>V</kbd> / <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>R</kbd> | `hyla review` |
| **5. CLI & Path Claims** | Driving sibling shells/tests and preventing concurrent file collisions | Yes | — | `hyla read` / `prompt` / `claim` |
| **6. Hyla Swarm** | Coordinator agent leading role-specialized workers across panes over a `#seq` board | Yes | — | `hyla swarm` · [docs](./swarm.md) |

---

## 1. Cross-Pane Handoff (`hyla handoff`)

Use **Handoff** when one agent has finished scoping a problem or investigating a bug and you want another agent (or an already open sibling pane) to pick up cleanly without pasting thousands of lines into a terminal.

![Cross-pane handoff dialog in Hyla](./images/pane-handoff.jpg)

*Open **Pane › Handoff to Another Agent…** to extract a structured brief and route it to a new split or an existing pane.*

How it works:

1. Press <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>X</kbd> (Windows/Linux: <kbd>Ctrl</kbd>+<kbd>Alt</kbd>+<kbd>X</kbd>) or choose **Pane › Handoff to Another Agent…**.
2. Hyla reads the source pane's recent timeline turns (prompts, actions, final text, omitting noisy thinking blocks — or the terminal tail if no structured log exists), current git branch/status, and any entries on the session's **Shared Context** board.
3. It writes a compact Markdown brief to disk and launches the target agent (Claude Code, Codex, `agy`, OpenCode, or Pi) in a split pane — or feeds an existing sibling pane — with a short pointer to read that brief and follow your instruction.

From the terminal or inside an agent:

```sh
hyla handoff --to codex "Implement the auth handler and unit tests"
hyla handoff --to-pane <pane-id> "Review the API contract and continue step 2"
hyla handoff --turns 8 --max-chars 8000 --to claude
```

---

## 2. Session Shared Context Board (`hyla context`)

When two or three agents work in parallel inside the same session (for example backend, frontend, and tests), they need shared facts — API schemas, database choices, or blocker notes — rather than full transcripts.

![Shared Context card in the Info side panel](./images/pane-context-board.jpg)

*The **Shared Context** card in the **Info** side panel (<kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>I</kbd>) displays every shared key, author badge, linked files, and the **Auto-sync** toggle.*

- **Incremental delivery, zero wasted tokens**: After running `hyla skill setup`, newly started agents read the board on `SessionStart`, and running Claude Code panes receive only entries posted or updated by *other* panes since their last prompt via `UserPromptSubmit`. When nothing changed on the board, nothing is injected.
- **Auto-sync turn summaries**: Enable **Auto-sync** in the Info card (or run `hyla context auto on`) so whenever an agent pane finishes a turn (`working → idle`), Hyla summarizes its latest output and changed files into that pane's own `auto:<pane>` slot without overwriting your manual notes.

```sh
hyla context set api-contract "POST /v1/login returns {token, expiresAt}" --files internal/auth/login.go
hyla context note "Switched SQLite connection pool to WAL mode"
hyla context ls
hyla context auto on
hyla context rm api-contract
```

---

## 3. Fork Agent Session

When you want to explore an alternative approach without polluting your current conversation — using the *same* coding agent — press **Pane › Fork Agent Session** (<kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>F</kbd>).

Hyla opens a split pane beside you and clones the full native conversation history using the agent's own fork command (`claude --fork-session`, `codex fork`, `pi --fork`, OpenCode `session.fork`, or `agy` `/fork`). Unlike Handoff, Fork preserves 100% of the same model's prior messages and tool context.

---

## 4. Adversarial Cross-Review

To prevent an agent from grading its own homework, press **Pane › Cross-Review with Another Agent** (<kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>V</kbd>, or `hyla review`).

Hyla deliberately picks a *different* installed agent from the one running in your focused pane, opens a read-only split beside it, and instructs it to inspect `git diff` rather than trusting the author's reasoning. See [Multi-Agent Arena & Cross-Review](./arena.md).

---

## 5. Direct CLI Control & Path Claims

Every pane in Hyla receives `$HYLA_SESSION` and `$HYLA_PANE`. After `hyla skill setup`, any agent can inspect or drive sibling panes directly and guard shared files against collisions:

![Side-by-side panes running handoff and shared context commands](./images/pane-split-collab.jpg)

*Two panes in one session checking `hyla handoff`, inspecting `hyla context ls`, and querying `hyla claim ls`.*

- **Read & drive another pane**:

  ```sh
  pane=$(hyla split --down -- go test ./...)
  hyla wait "$pane" --exit || hyla read "$pane" -n 80
  hyla prompt <other-pane> "Check the failing test output above"
  hyla diff <other-pane>
  ```

- **Prevent simultaneous edits with `hyla claim`**:

  ```sh
  hyla claim add "internal/auth/*" --mode block --reason "Migrating auth tokens" --ttl 1800
  ```

  When another agent in the repository tries to write a claimed path, Hyla's `PreToolUse` hook warns it (`warn`) or blocks the write (`block`) and prints which pane holds the lock and why. See [CLI](./cli.md) and [Factory & Guardrails](./factory.md).
