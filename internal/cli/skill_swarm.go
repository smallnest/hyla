package cli

// swarmSkillGuide is the standalone /pane-swarm skill bundled with Hyla and
// installed alongside the hyla skill via `hyla skill setup`.
const swarmSkillGuide = `---
name: pane-swarm
description: Coordinate multiple coding agents (Claude Code, Codex, Antigravity, OpenCode, Pi, Pigo) across Hyla panes with distinct roles, keeping the current agent pane as coordinator over a shared #seq message board. Use when the user invokes /pane-swarm or asks to fan out a task across specialized agent panes inside Hyla ($HYLA_PANE).
---

# Hyla Pane Swarm (/pane-swarm)

Run a multi-agent, multi-pane swarm inside Hyla with your **current pane (` + "`$HYLA_PANE`" + `) as ` + "`@coordinator`" + `**. Each worker gets its own tiled pane, standalone Markdown brief, optional path claims or git worktree, and communicates over a sequenced ` + "`#seq`" + ` message board with ` + "`@mention`" + ` routing and ` + "`#channel`" + ` scoping.

## Preflight

1. Verify you are inside Hyla: ` + "`test -n \"$HYLA_PANE\"`" + `. If not set, explain that ` + "`/pane-swarm`" + ` requires running inside a Hyla pane.
2. Check if you are a worker: if ` + "`$HYLA_SWARM_MEMBER`" + ` is already set, follow the **Worker Workflow** below instead of starting a new swarm.
3. **Never start an isolated ` + "`HYLA_HOME`" + ` daemon.** Always drive the active Hyla daemon that owns ` + "`$HYLA_PANE`" + `; spawning a separate ` + "`hylad`" + ` under a custom ` + "`HYLA_HOME`" + ` creates invisible panes that do not appear in the user's Hyla window. If ` + "`hyla swarm init`" + ` or ` + "`hyla swarm status`" + ` fails because the running ` + "`hylad`" + ` is outdated (e.g. ` + "`unknown method`" + ` for ` + "`swarm.*`" + `), stop and ask the user to restart Hyla or run ` + "`hyla daemon restart`" + ` instead of working around it.
4. Check available coding agents before choosing heterogeneous roles:
   ` + "`for a in claude codex agy opencode pi pigo; do command -v \"$a\" >/dev/null && echo \"$a\"; done`" + `

## Coordinator Workflow (` + "`@coordinator`" + ` in ` + "`$HYLA_PANE`" + `)

### 1. Initialize the swarm

    hyla swarm init "<short title>" --goal "<one-line outcome>"

### 2. Choose roles, agents, and workspaces

Spawn one pane per distinct role. Pick the workspace mode that prevents collisions:

- **Shared checkout (` + "`--workspace inherit`" + `, default)**: use for read-only reviewers/verifiers, or writers with disjoint files. Always pass ` + "`--files \"path/or/glob\"`" + ` so Hyla auto-registers Path Claims.
- **Isolated worktree (` + "`--workspace worktree`" + `)**: use whenever two workers might edit overlapping files, run separate builds, or explore competing designs. Each worker gets branch ` + "`swarm/<id>/<name>`" + `.
- **Context inheritance (` + "`--fork coordinator`" + `)**: same-agent workers fork natively; cross-agent workers receive a structured handoff brief automatically.
- **Sharding**: use ` + "`--tasks \"a,b,c\"`" + ` or ` + "`--count N`" + ` to spawn ` + "`<name>-1..k`" + ` with the shared brief.
- **Cross-model roles**: pass ` + "`--agent <claude|codex|agy|opencode|pi|pigo>`" + ` and optionally ` + "`--model <name>`" + `.

Example:

    hyla swarm add api --role "Backend Engineer" --agent claude --files "internal/auth/*" \
      "Implement JWT signing and middleware. Run go test ./internal/auth/.... Report changed files and test output with hyla swarm post \"@coordinator [done] ...\"."
    hyla swarm add ui --role "Frontend Engineer" --agent codex --workspace worktree \
      "Update the login flow to store JWT tokens. Run frontend checks and report branch + diff summary with hyla swarm post \"@coordinator [done] ...\"."
    hyla swarm add qa --role "Verifier" --agent agy --channels qa \
      "Run go test ./... and report any failures with file:line via hyla swarm post \"@coordinator ...\"."

### 3. Write standalone briefs

A worker in a sibling pane has not seen your conversation. Every brief must state:
- What the worker owns (and what it must not touch).
- Shared contracts or decisions (put them on ` + "`hyla context set <key> <value>`" + `).
- The exact verification command to run.
- How to report back: ` + "`hyla swarm post \"@coordinator [done] <summary>\"`" + `.

### 4. Coordinate without polling

Never use shell ` + "`sleep`" + ` loops to poll workers. Use Hyla's blocking wait and incremental board reads:

    hyla swarm status                        # roster, read cursors, stall diagnostics
    hyla swarm wait --mentions --timeout 15m # block until a worker posts @coordinator
    hyla swarm wait --worker api --idle      # wait until one worker leaves working
    hyla swarm board --unread                # read unread posts and advance cursor
    hyla swarm send api "Switch expiry to 15m and re-run tests"
    hyla swarm overview --open               # open or reuse the live Markdown overview pane

` + "`hyla swarm send`" + ` posts ` + "`@worker <msg>`" + ` and nudges idle worker panes safely (it never interrupts a ` + "`working`" + ` pane or types into ` + "`@coordinator`" + `).

Session → Swarm Board shows active groups, member states and recent
messages. Refresh to see new posts. The desktop Post button writes as
the user. Workers should use hyla swarm post from their own panes.
Use hyla swarm board --peek to inspect messages without moving the cursor.

### 5. Recover from stalls

Check ` + "`hyla swarm status`" + ` when a swarm stops progressing:

| Stall kind | Meaning | Action |
| --- | --- | --- |
| ` + "`unread_coordinator`" + ` | Workers posted after your read cursor | Run ` + "`hyla swarm board --unread`" + ` |
| ` + "`unanswered_mention`" + ` | An idle worker was ` + "`@mentioned`" + ` and has not replied | Run ` + "`hyla read <pane> -n 60`" + `, then ` + "`hyla swarm send <worker> ...`" + ` |
| ` + "`exited_silent`" + ` | Worker exited or errored without posting | Inspect ` + "`hyla read <pane> -n 80`" + ` and respawn or take over |
| ` + "`all_idle`" + ` | Every live member is idle with no pending posts | Integrate completed work or send the next assignment |

### 6. Integrate and clean up

1. Review each worker's changes. For worktree workers, inspect ` + "`git diff HEAD...swarm/<id>/<name>`" + ` and merge or cherry-pick what you accept.
2. Run the project's tests/checks yourself on the integrated tree.
3. Remove finished workers (and clean worktrees): ` + "`hyla swarm kill <worker> --remove-worktree`" + `.
4. Close the swarm while keeping your coordinator pane alive:
   ` + "`hyla swarm done \"<summary of changes and verification>\"`" + `

## Worker Workflow (` + "`$HYLA_SWARM_MEMBER`" + ` is set)

1. Read your standalone brief file first (named in your startup prompt).
2. Stay within your assigned files, role, and worktree/branch.
3. Check updates with ` + "`hyla swarm board --unread`" + ` and shared facts with ` + "`hyla context ls`" + `.
4. Post progress, blockers, and final results to ` + "`@coordinator`" + ` (or the member that added you):
   ` + "`hyla swarm post \"@coordinator [done] <changed files, tests, caveats>\"`" + `
5. Only kill helper workers that you spawned yourself.
`
