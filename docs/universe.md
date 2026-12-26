---
title: Parallel Universe
description: Run several agents on the same prompt, compare live metrics and back-end responses, and combine the best parts of each lane into a fourth version.
---

# Parallel Universe

Write once. Explore every possibility.

Parallel Universe gives a prompt to several agents at once. Each agent works in its own branch and worktree. Hyla then shows every result side by side: in the browser for front ends, and as compared HTTP responses for back ends. When you see the pieces you like, `Combine` starts a fourth agent that builds a new version from them.

## When to use it

- **Design choices.** Compare three different home page layouts with one prompt.
- **Back-end behaviour.** Send the same request to several implementations and compare status, latency and body.
- **Risk-free experiments.** Every lane has its own worktree. Nothing is merged until you pick a lane.

## How it works

Each lane is an agent session in its own worktree (`arena/<id>/<agent>`). The `hyla universe preview` page mirrors scroll, clicks, typing and navigation between the lanes. The page also adds:

- **Metrics panel.** Each lane shows its test result, memory (RSS), latency, changed lines and commits. The panel refreshes every two seconds from `/universe/metrics`.
- **Request comparison.** Enter a method, path and optional body. Hyla sends the request to every lane and shows status, latency and the response body side by side. It marks responses that are identical in every lane.
- **Combine.** Type what you want from each lane. Hyla starts an agent that reads every lane's worktree and creates branch `arena/<id>/combine` in a new Hyla session.

When `HYLA_PANE` is set, `--pane` opens the preview in a browser pane split beside your current pane. Without it, Hyla opens the page in a new session.

## Usage

```sh
# Race three agents on one prompt, with a check command
hyla arena start --agents claude,codex,opencode --test "go test ./..." \
  "Redesign the home page: give me three completely different approaches"

# --cmd sets each lane's dev server; {port} is replaced per lane. Without --cmd
# Hyla reads the dev command from the worktree (package.json, deno.json,
# Makefile, Django, Cargo, Go, or a lone index.html) and passes the port in
# PORT and HOST.
# An arena's --test command runs automatically if no lane has a check result yet,
# or pass --test "<cmd>" explicitly.
hyla universe preview <arena-id> --cmd "go run ./cmd/web -addr 127.0.0.1:{port}" --pane

# Combine the parts you want into a fourth version
hyla universe combine <arena-id> "A's navigation bar, B's layout, C's colours"
```

In the preview page:

1. Tick **Mirror scroll, clicks, typing and navigation from the first pane** to repeat the first lane's actions, form input and route in the others. Password, hidden and file inputs are excluded. Use `data-hyla-sync="off"` to exclude a field or form. Only enable mirroring with trusted lanes and test data. Routes include the query string and fragment.
2. Compare the **Tests**, **Memory**, **Latency**, **Changes** and **Commits** cells in each lane card.
3. To compare back ends, fill **Request** with `GET /api/health` (or a method, path and body) and click **Send**.
4. In **Combine**, write what to take from each lane and click **Combine**. Hyla prints the new session, pane, branch and worktree.

## Example

```text
$ hyla arena start --agents claude,codex --test "go test ./..." "Add rate limiting to the login handler"
arena 3f2a91c0  status: running

$ hyla universe preview 3f2a91c0 --cmd "go run ./cmd/web -addr 127.0.0.1:{port}" --test "go test ./..." --pane
tests: 2 lanes passed
preview: http://127.0.0.1:49213/  (browser pane pane 9c4e1b2)
```

After the lanes serve requests, the request form shows:

```text
GET /api/health                          Same response in every lane
claude  200   3 ms   {"ok":true}
codex   200   6 ms   {"ok":true}
```

Then `Combine` makes a new session:

```text
combine session wf7b1c2d  pane 4d8f0a1  branch arena/3f2a91c0/combine
```
