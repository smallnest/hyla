<p align="center">
  <img src="resources/icon.png" width="128" height="128" alt="Hyla">
</p>

<h1 align="center">Hyla</h1>

<p align="center">
  <b>A terminal for coding agents, on macOS, Windows and Linux.</b><br>
  Sessions that outlive the window. Agents that work in parallel.<br>
  Guardrails that keep parallel work safe.
</p>

<p align="center">
  <img src="docs/images/readme/hero.jpg" alt="Hyla: the session sidebar on the left, a Claude Code session in the middle, the Files panel on the right">
</p>

Run Claude Code, Codex, OpenCode, Antigravity, Pi or Pigo each in its own session.
Hyla groups the sessions by project in a sidebar that shows which are
working, which need you and which are done. It keeps them in a daemon of its
own, so closing the window does not stop them. And it gives the agents the
tools that parallel work needs: isolated worktrees, an arena to race them, a
merge queue to land their branches.

Hyla started as a fork of [Kero](https://kero.sh) — `smallnest/kero`, itself a
fork of `egoist/kero` — and has since gone its own way: a name and a look of
its own, and every feature below.

## Why Hyla

A terminal runs one shell. Hyla runs a **team of agents** and answers the hard
questions:

- **Which agent needs me now?** The sidebar marks each session working,
  waiting, idle, error or exited. <kbd>⌘</kbd> <kbd>J</kbd> jumps to the next
  one that needs you.
- **Do the agents trip over each other?** Each session can work in a git
  worktree of its own. Path claims and Clash Radar catch collisions before
  they reach `main`.
- **Which agent did the job best?** The Arena races Claude Code, Codex, OpenCode,
  Antigravity, Pi and Pigo on one prompt and picks the winner.
- **Is the merge safe?** The Merge Queue lands branches in trains, with tests,
  a browser replay and an anti-cheat diff guard.
- **I am away from my computer.** Hyla Pocket shows the live session on your
  phone, and the Feishu bot runs turns from a chat.

## Sessions outlive the window

Sessions run in `hylad`, a small daemon. Quit Hyla and let it go: the agents
keep working, the panes keep their scrollback, and agents that are mid-task
resume their conversation when you come back. Reopen the window and every
session is as you left it.

- **Panes:** terminal, browser, file, chat view, timeline, subagents, and
  plugin panes. Split right, down, left or up, zoom one pane, and move panes as
  you like.
- **Quick Terminal:** <kbd>⌃</kbd><kbd>`</kbd> drops a terminal over the panes
  from any app.
- **Past conversations:** `hyla history` and `hyla resume` bring back an
  earlier agent conversation as a new session.

## Status at a glance

Each pane shows what its program does: **working**, **waiting** for you,
**idle**, **error** or **exited**. Hyla reads this from the screen, from agent
hooks, and from programs that report their own state with the Program Status
Protocol:

```sh
hyla report working  --title "run tests" --progress 3/10
hyla report blocked --title "run tests" --kind permission
hyla report done    --id build/test --title "build"
```

Hyla notifies you when an agent finishes, fails or is blocked. It can also
notify you by sound, by a Dock badge, or by a bounce of the Dock icon.

<br>

<table>
<tr>
<td width="50%"><img src="docs/images/readme/palette.jpg" alt="The command palette lists sessions and commands"></td>
<td width="50%"><img src="docs/images/readme/changes.jpg" alt="The Changes panel shows the agent's uncommitted work"></td>
</tr>
<tr>
<td><em>The command palette (<kbd>⌘</kbd><kbd>P</kbd>) goes to any session or runs any command.</em></td>
<td><em>The Changes panel shows the branch and every file the agent changed this turn. Revert or Keep each change.</em></td>
</tr>
</table>

## A CLI that agents can drive

The `hyla` command lets a shell script or another agent start sessions, split
panes, type into them, wait on them and read their screens. An agent can run
the app as its tool.

```sh
hyla new -n fix-login --worktree fix-login   # a session on a new branch, in its own worktree
hyla split --down -n dev-server -- npm run dev
hyla prompt fix-login "Fix the failing login test"   # send, wait, print the screen
hyla wait fix-login --for idle --timeout 10m
hyla read fix-login --lines 80
hyla diff fix-login --turn
```

`hyla ls --json` and `hyla status --json` give scripts structured data.
`hyla actions` lists the actions available through `hyla do <action>`, such as `hyla do settings.open` or
`hyla do palette.open`.

### Agent workflows

Run `hyla skill setup` to install [Hyla and four workflow skills](docs/agents.md).
Open **Session → AI Workspace** with **Cmd/Ctrl+Shift+I**, describe a task
and paste the suggested prompt into your agent. Try `/dream plan overnight tests`.
Use `hyla skill show hyla` and `hyla skill show pane-swarm` to inspect the
guides bundled with your installed build. The [roadmap](docs/roadmap.md)
tracks the current source.

- Compare competing solutions in [Parallel Universe](docs/universe.md) or split roles across a [Pane Swarm](docs/swarm.md).
- Schedule experiments with [Dream Mode](docs/dream.md).
- Move a checkout between machines with [Agent Wormhole](docs/wormhole.md).

## Multi-agent work, without the chaos

<table>
<tr>
<td><img src="docs/images/readme/arena.jpg" alt="The Multi-Agent Arena dialog: a prompt, the agents to race, a test command and a directory"></td>
</tr>
<tr>
<td><em><b>Arena</b> (<kbd>⌘</kbd><kbd>⇧</kbd><kbd>A</kbd>): race agents in isolated worktrees, run the tests on each, and merge the winner.</em></td>
</tr>
</table>

- **Worktrees:** <kbd>⌘</kbd><kbd>⌥</kbd><kbd>T</kbd> starts a session in a git
  worktree of its own, on a new branch. Hyla removes the worktree when you
  close the session, unless it holds uncommitted work.
- **Arena** (<kbd>⌘</kbd><kbd>⇧</kbd><kbd>A</kbd>): give one prompt to
  Claude Code, Codex, OpenCode, Antigravity, Pi and Pigo. Each agent works in its own
  worktree and branch. Run the test suite on all of them at once, compare the
  diffs, and merge the winner. Hyla verifies that the winner's worktree is
  clean and removes the losing worktrees.
- **Cross-Review** (<kbd>⌘</kbd><kbd>⇧</kbd><kbd>V</kbd>): a different
  installed agent audits the diff in a read-only split pane. A second model
  finds what the first one missed.
- **Fork** (<kbd>⌘</kbd><kbd>⇧</kbd><kbd>F</kbd>): clone an agent's full
  conversation into a split, and try two ways to solve the task.
- **Handoff** (<kbd>⌘</kbd><kbd>⇧</kbd><kbd>X</kbd>): write a brief of the
  current turns, the branch state and the context board, and give it to another
  agent or pane.
- **Shared Context** (<kbd>⌥</kbd><kbd>⌘</kbd><kbd>I</kbd>): notes and
  decisions that every pane in the session can read. Hyla sends only what is
  new to each pane.
- **Subagents pane** (<kbd>⌥</kbd><kbd>⌘</kbd><kbd>S</kbd>): every subagent
  that the session's agents started, with its prompt, its time and the step it
  runs now.

<p align="center">
  <img src="docs/images/readme/subagents.jpg" alt="The subagents pane lists the Explore and general-purpose subagents of a Claude Code session">
</p>

## Guardrails at scale

The features above let many agents work at once. These features keep that
work safe:

- **Path claims:** `hyla claim add src/auth --mode block` reserves paths for
  one pane. A hook blocks another agent's edit of those paths.
- **Clash Radar:** `hyla clash check` does a trial merge of branches in a
  temporary worktree, and reports the conflicts before you merge.
- **Merge Queue** (<kbd>⌘</kbd><kbd>⇧</kbd><kbd>M</kbd>): add finished
  sessions, then run them as trains of up to four branches with a test
  command. A conflict goes back to its agent's pane, with the error. A failed
  train is bisected, so that only the branch at fault is held back.
- **Anti-cheat diff guard:** before a lane merges, Hyla inspects its diff for
  deleted tests, new `t.Skip` or `#[ignore]`, and changes to CI, linter or
  `package.json` scripts. A flagged lane goes to a person for approval.
- **Browser replay gate:** `hyla browser record` saves a flow as JSON.
  `hyla browser replay` runs it with no LLM calls and compares screenshots
  against the baseline. The queue can run it on every lane.
- **Deny and Teach:** choose Deny in the Changes panel, and Hyla reverts the
  change and appends a rule to `AGENTS.md` or `.hyla/rules.md`, so that the
  agent does not make it again.
- **Factory:** `hyla factory start --issues 17,20,23` runs GitHub issues
  overnight in isolated worktrees, with a limit on time, output size and
  repeated errors. Verified branches go straight into the merge queue, and a
  digest goes to Feishu.

## One window for the whole task

<table>
<tr>
<td>
The session keeps its files, its changes and its context beside the panes:

- **Files** (<kbd>⌥</kbd><kbd>⌘</kbd><kbd>F</kbd>): the session's folder as a
  tree, and any file you pick.
- **Changes** (<kbd>⌥</kbd><kbd>⌘</kbd><kbd>G</kbd>): the files the agent
  changed since the last turn, the last commit or the default branch. The
  diffs follow the files as the agent edits them.
- **Info** (<kbd>⌥</kbd><kbd>⌘</kbd><kbd>I</kbd>): the working directory, the
  processes, the listening ports (a click opens one), and the shared context
  board.
- **Browser panes** with their own ad blocker (EasyList, EasyPrivacy and
  more), shared cookies, and a scriptable page.
- **Drag and drop:** drop files into a pane, drop a pane on another pane to
  split there, and drop a folder on the sidebar to start a session in it.
</td>
<td width="40%"><img src="docs/images/readme/settings.jpg" alt="Settings: translucent window, dissolve session animation, background opacity and blur, and fonts"></td>
</tr>
</table>

## Remote machines

A session can run on another machine and still sit in this window's sidebar,
beside the ones on this computer. Each machine runs its own `hylad`, so your
laptop can sleep while the work goes on.

| Where | How |
|---|---|
| **SSH** | Add an SSH host, or run `ssh` in a pane. It uses your `~/.ssh/config`. |
| **WSL** | `wsl://Ubuntu` |
| **Kubernetes** | Add a K8s pod. Hyla runs `kubectl exec` with your kubeconfig. |
| **Another Hyla, Tailcat** | A pair code, no account on either side. WireGuard between the machines, and a relay only to find the peer. |
| **Another Hyla, BeaconTower** | A pair code, through a relay you host yourself. Each client has one X25519 + PSK tunnel with all streams multiplexed. |
| **This machine, TCP** | A listener on your network, with a password. |

The app offers to install or update Hyla on a host over the connection. If a
host drops, its sessions stay and **Reconnect Host** brings them back.

**BeaconTower** is a standalone relay, `cmd/beacontower`. Run it on any VPS:

```sh
curl -fsSL https://github.com/smallnest/hyla/releases/latest/download/install-beacontower.sh | sh
beacontower -listen :7474 -token your-relay-secret
```

## Your sessions, from anywhere

- **Hyla Pocket** (HylaPocket), an Android app, shows the live sessions of a
  machine, the real terminal screen, and a key row. Connect it with a pair-code
  QR or an address and a password. The phone is a window, not a copy.
- **The Feishu and Lark bot** runs turns in Hyla's own sessions from a chat.
  Send `/new`, `/ls`, `/status` or a plain prompt. The bot answers with a
  streamed card: the state, the model, the tokens, the context use and the
  time. Permission requests become buttons, and questions with choices become
  card buttons. The session stays in the sidebar, so you can watch or take it
  over. The bot uses a long-lived WebSocket, so you need no public endpoint.

## Plugins

A plugin can be three things, and each one has its own weight:

1. **A pack.** A folder of TOML, images and themes: how to detect an agent, an
   icon for the sidebar, a Ghostty theme, a window wash, a pet, key
   bindings, skills and actions. No process. It reloads at once.
2. **A daemon or app host.** A separate process that speaks JSON-RPC 2.0 over
   stdio, a Unix socket or a named pipe. It can add agent detection, timelines,
   chats and channel drivers, or app actions and UI slots.
3. **A UI.** Declarative UI nodes that Hyla draws natively, or a sandboxed
   WebView on `hylaplugin://` with a strict CSP. Both mount in the info card,
   the side tabs, a pane, the menus, the palette and Settings.

The SDKs are in Go (`sdk/go/hylaplugin`) and TypeScript (`sdk/ts`). A plugin
asks for permissions, such as `pane.write`, `session.create`,
`filesystem.workspace` or `media.capture`, and the user grants them. Packages
are `.hylapkg` files with a SHA-256 checksum. Install them with
`hyla plugin install`. The repository ships these plugins:

| Plugin | What it gives you |
|---|---|
| `hyla.timeline` | A timeline of the agent's turns, tools, reasoning and subagents. |
| `hyla.magpie` | A card of the Magpie gateway's usage, cost and plan quota. |
| `hyla.podcast` | Podcasts with transcripts, translation and an AI guide. |
| `hyla.music` | A music player with synced lyrics and a footer mini-player. |
| `hyla.iptv` | Live TV with an EPG and M3U import. |
| `hyla.camera` | A camera pane that records to your Downloads folder. |
| `hyla.pomodoro` | A focus timer with a task queue and a 7-day history. |
| `hyla.webgames` | HTML5 games in a pane that pause when an agent needs you. |
| `hyla.hongguo` | Short dramas in a pane, with picture-in-picture. |

## Make it yours

- **The frog.** Hyla, the red-eyed tree frog, sits on the edge of the
  window. It hops when a session needs you, reads while an agent works, and
  sleeps when all is calm. Press it, drag it, or change it with `hyla pets`.
- **The window.** Liquid Glass, Plastic, or a plain material. The background
  can be translucent or blurred. A picture can go in the sidebar and behind the
  panes. The session switch can dissolve, slide, push, cover or zoom.
- **The terminal.** Ghostty under the hood: any Ghostty theme, the monospaced
  fonts on your machine, ligatures, and the text thickener.
- **Languages.** English, 简体中文 and 日本語, for the app and the docs.
- **Sync.** Keep the configuration the same on every computer through WebDAV,
  an S3 bucket or a GitHub repository. Hyla seals the snapshot with Argon2id
  and AES-256-GCM before it leaves the machine.
- **Recording.** <kbd>⌘</kbd><kbd>⌥</kbd><kbd>R</kbd> records the window to
  an MP4 file, web views included.
- **Updates.** Ed25519-signed releases. Hyla checks for them, downloads them
  and installs them.

## Install

Download Hyla from the [releases page](https://github.com/smallnest/hyla/releases), then choose **Hyla › Install Command Line Tool…** to put `hyla` on your `PATH`.

On macOS, Homebrew can do it, picking the Apple Silicon or Intel disk image:

```sh
brew tap smallnest/hyla
brew trust smallnest/hyla
brew install --cask hyla
```

The cask is in a tap of its own; Homebrew asks you to trust a tap outside `homebrew-cask` once, which is what `brew trust` answers.

To run sessions on a Linux server, a Mac or a Windows PC, install the server build there, then add the machine in **Settings › Hosts**:

```sh
curl -fsSL https://github.com/smallnest/hyla/releases/latest/download/install-server.sh | sh
```

On Windows, in PowerShell:

```powershell
irm https://github.com/smallnest/hyla/releases/latest/download/install-server.ps1 | iex
```

Then start a session:

```sh
hyla new -n fix-login -- claude
```

See the [docs](docs/index.md) for more, and the
[architecture](docs/architecture.html) for how the pieces fit.

> **On macOS, the app is not signed with an Apple Developer ID.** The first time you open it, Control-click (or right-click) **Hyla.app** and choose **Open**, then confirm. If macOS still refuses, run:
>
> ```sh
> xattr -d com.apple.quarantine /Applications/Hyla.app
> ```
>
> Apps installed from the earlier `egoist/kero` releases do not update to these releases on their own: install one of these once.

Hyla was called **Kero** up to 2.1.37. Apps of those releases (`smallnest/kero`) do not update to Hyla on their own either: install Hyla once. Hyla keeps its own directory (`~/.config/hyla`, `~/Library/Application Support/hyla` on macOS) and configuration, and leaves a Kero's where they are, so the two can live side by side.

## Local desktop build

With Go and Python 3 installed, run `./scripts/build-dev.sh` from a POSIX
shell. Run `build/dev/hyla` to open the app or `build/dev/hyla help` to
check the CLI. Repeat the build command after edits. It refreshes the
embedded daemon sources and reuses Go's build cache.

This development binary omits VCS metadata, the symbol table and DWARF
debug information. It disables optimization and inlining for the window,
CLI and daemon packages, which can slow execution. For debugging or
profiling use `go generate ./internal/buildinfo && go build ./cmd/hyla`.

## Prior art

- [**Rex**](https://www.superlogical.com/rex/docs/installation): a native terminal and multiplexer in one app, with sessions that persist through a server and a scriptable CLI.
- [**Herdr**](https://github.com/herdrdev/herdr): a terminal multiplexer for running many coding agents in one terminal, with agent status detection.

## License

MIT
