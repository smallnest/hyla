---
title: Command Line
description: Drive Hyla sessions and panes from a shell or a script with the hyla CLI.
---

# Command Line

The `hyla` command drives sessions from any shell: yours, a script's or an agent's. Install it with **Hyla › Install Command Line Tool…**.

## Targets

Most commands take a **target**: a session or a pane. A target can be:

- an id, or any unique prefix of it
- a session's name
- a session, which stands for its focused pane

Inside Hyla, `$HYLA_SESSION` and `$HYLA_PANE` name the session and pane a command runs in, and they're the default target.

## Sessions and panes

```sh
hyla ls                          # every session and its panes
hyla new -n api -d ~/code/api    # start a session, print its id
hyla new -- npm run dev          # start one running a command
hyla split --down -- npm test    # a pane beside this one
hyla split --url localhost:3000  # a browser pane showing a page
hyla rename api backend          # rename a session
hyla focus backend               # show it in the app
hyla close backend               # end a session (or, given a pane, the pane)
hyla close fix-login --remove-worktree   # and remove its own worktree
hyla restart <pane>              # start an exited pane's shell again
```

`hyla new` options:

| Flag                        | Meaning                                         |
| --------------------------- | ----------------------------------------------- |
| `-p`, `--project <name\|id>` | The project to put it in (default: by directory) |
| `-n`, `--name <name>`       | Name the session                                |
| `-d`, `--dir <dir>`         | Start it there (default: the current directory) |
| `-f`, `--focus`             | Show it in the app                              |
| `-w`, `--wait`              | Wait for its command to end, and exit with its status |
| `-u`, `--url <url>`         | Open a browser showing the page instead of a shell |
| `--worktree <branch>`       | Start it in a git worktree of its own, on a new branch ([more](./changes.md#sessions-in-their-own-worktree)) |
| `--base <ref>`              | The branch the worktree's starts from (default: the default branch) |

## Typing and reading

```sh
hyla send api "npm run migrate" --enter   # type text, then press Enter
hyla send api -e 'y\n'                    # interpret \n \r \t \e \xHH escapes
hyla key api ctrl+c                       # press keys
hyla read api -n 40                       # the last 40 lines on screen
hyla read api -a                          # the screen with its scrollback
```

`hyla key` understands `enter`, `tab`, `escape`, `up`, `down`, `left`, `right`, `backspace`, and modifiers such as `ctrl+c` or `ctrl+d`.

## Waiting

```sh
hyla wait api                             # until it stops working
hyla wait api --for waiting,error --timeout 10m
hyla prompt review "summarize the diff"   # send + Enter, wait, print the screen
```

`hyla wait` prints the pane's status when it returns. `hyla prompt` sends text and Enter, waits until the pane stops working, then prints its screen. It's the quickest way to ask another agent something.

### Waiting for a command

A command such as `make test` doesn't show as *working*, so to wait for one to finish, start it with `--wait`. `hyla` then exits with the command's own status:

```sh
if hyla split --down --wait -- make test; then
  echo "tests passed"
fi
```

`hyla wait --exit` does the same for a pane that is already running a command it started with:

```sh
pane=$(hyla split --down -- go test ./...)
# … do other things …
hyla wait "$pane" --exit --timeout 10m
echo "go test exited with $?"
```

The pane stays open after the command, with its output, so you can `hyla read` it. Waiting for a command doesn't work with `cmd` as the shell, which can't tell when one ends.

## Watching

`hyla events` prints what happens to sessions and panes as it happens, one line per event, until you stop it. A script can follow every agent at once this way, without polling `hyla status`.

```sh
hyla events                               # every session
hyla events api                           # one session, or one pane
hyla events -p hyla                       # one project's sessions
hyla events --for waiting,error           # only panes going to these statuses
hyla events --json | jq -r .name          # one JSON object per line
hyla events --for waiting --once          # exit after the first one
```

```
12:04:31  api x78n9ss  working → waiting  Allow Bash: rm -rf dist?
12:04:40  api  renamed api → backend
```

| Event | When | Fields |
| --- | --- | --- |
| `pane.status` | A pane's status changes | `pane`, `from`, `to`, `message`, `kind`, `agent`; `exitCode` when it goes to exited |
| `command.exited` | The command a pane started with ends, and its shell goes on | `pane`, `exitCode` |
| `pane.created`, `pane.closed` | A pane starts or closes | `pane` |
| `session.created`, `session.closed` | A session starts or closes | |
| `session.renamed` | A session's name changes | `from`, `to` |
| `session.moved` | A session moves to another project | `from`, `to`, the projects' ids |
| `notice` | A program in a session sends a desktop notification | `pane`, `title`, `body` |

With `--json`, every event also has `event`, `time` (unix ms), `session`, `project` and `name`, the session's name as the sidebar shows it.

`hyla events` reports what changes from now on: for what is there already, use `hyla ls --json`. Given a target, it stops when the target closes. `--once` exits after the first event that matches, with `1` if the target closes first or `--timeout` passes. hylad sends its state when it settles, so a status that lasts only a moment, such as a blip of working, may not show.

## Browsing

`hyla browser` drives a browser pane's page the way `hyla send` and `hyla read` drive a terminal: it clicks, types, reads the page and takes pictures of it. Its target is a browser pane, or a session, for its browser. With no target, it drives the browser of the session it runs in.

```sh
hyla split --url localhost:3000            # open the page, print the pane's id
hyla browser open localhost:3000/todos     # go to a page, and wait for it to load
hyla browser snapshot                      # what's on the page, each element with a ref
hyla browser type --ref e3 "Buy milk" --enter
hyla browser click --ref e5
hyla browser wait '.todo-list li'          # until an element shows
hyla browser wait --text "1 item left"     # until the text shows
hyla browser text                          # the page's text
hyla browser text h1                       # an element's
hyla browser click 'button[type=submit]'
hyla browser screenshot -o page.png
hyla browser eval 'document.title'
```

| Command                         | What it does |
| ------------------------------- | ------------ |
| `open <url>`                    | Go to a page, and wait for it to load |
| `back`, `forward`, `reload`     | Go back or forward, or load the page again, and wait for it |
| `text [selector]`               | Print the page's visible text, or the first matching element's |
| `html [selector]`               | Print the page's HTML, or the element's |
| `snapshot [selector]`           | Print what the page shows as a tree of roles and names (`button "Add"`, `textbox "Email"`), each element with a ref, or the element's part of it |
| `click <selector>`              | Click the element, as a mouse does |
| `type <selector> <text…>`       | Type text into a field, in place of what it holds; `--enter` presses Enter after it, which submits its form |
| `wait [selector] [--text text]` | Wait until the element shows, or the text does; with neither, until the page loads |
| `eval <js…>`                    | Run JavaScript in the page and print its value: a string as it is, anything else as JSON |
| `screenshot [-o file.png]`      | Save a picture of the page, and print where; `-o -` writes it to stdout |
| `cookies save [file]`           | Save the browser's cookies to a file, or print them; `--domain` keeps a site's |
| `cookies load <file>`           | Load cookies from a file; `--domain` loads a site's |
| `record start\|stop\|status`    | Record browser actions into a deterministic JSON flow (`--name`, `-o`) |
| `replay <flow.json>`            | Replay a recorded flow without an LLM and compare screenshot baselines |

Selectors are CSS selectors; quote them in the shell. Anywhere a command takes a selector, `--ref` takes a ref from `snapshot` in its place: `hyla browser click --ref e5`. An element keeps its ref until the page goes to another, and a ref whose element is gone fails rather than guess another. Commands that need an element wait for it to appear, and `--timeout` (default `10s`) sets how long they, and the page loads, may take. `type` and `eval` take `-` for text from stdin.

Clicking and typing send the events a real mouse and keyboard would, so pages built with React and other frameworks see them. Every command works on any browser pane, shown or not: a screenshot of a pane not on screen takes no focus from what you are doing.

Browser panes share their cookies, and keep them when Hyla restarts. `cookies` saves them in Playwright's storage state, as JSON, or for a file named `.txt`, as a Netscape `cookies.txt`, which curl and browser extensions write; `load` reads either. Cookies sign you in to sites: share their file only with what you'd trust with your logins. They stay on this Mac, so programs on a host can't save or load them.

Like `hyla do`, `hyla browser` needs Remote Control, in **Settings › Agents**, and the app to be open.

## Past conversations

```sh
hyla history                     # agents' conversations panes ran, the last to run first
hyla history -p hyla -n 50       # one project's, up to 50
hyla history login --json        # those matching "login", as JSON
hyla resume 13b9                 # resume one: its id, a prefix of it, or its name
hyla resume fix-login -f         # and show it in the app
```

`hyla resume` starts a session that resumes the conversation, in its directory and project, and prints the session's id. A conversation a pane still runs gives that session instead. See [Past conversations](./sessions.md#past-conversations).

## Status

```sh
hyla status api --json                    # status, program, directory
hyla report working "Running migrations"  # report your own status
hyla notify "Need your input"             # flag this pane as needing you
```

See [Status & Notifications](./status.md) for the states.

## Changes

```sh
hyla diff                                 # the pane's uncommitted changes, as git diff prints them
hyla diff --turn                          # what its agent changed in its last turn
hyla diff review --branch                 # since the default branch
```

See [Changes](./changes.md).

## Arena, cross-review and merge queue

```sh
hyla arena start --agents claude,codex,agy --test "go test ./..." "Add auth"
hyla arena test <arena-id>
hyla arena pick <arena-id> claude

hyla review --branch --reviewer codex

hyla mq add <session> --check "go test ./..." --flow .hyla/flows/checkout.json
hyla mq run --train 4 --cleanup --feishu-chat <chat-id>
hyla mq approve <lane-id>

hyla claim add "internal/auth/*" --mode block
hyla clash check --base main --branches feat/a,feat/b --cmd "go test ./..."

hyla rule add "Never bypass SQL params" --file internal/db/query.go

hyla universe start --agents claude,codex "<prompt>"
hyla universe preview <arena-id> --pane
hyla universe preview <arena-id> --cmd "npm run dev -- --port {port}" --pane
hyla universe combine <arena-id> "<request>"

hyla dream start --modes quality,testing --cmd "go test ./..." --max-minutes 45
hyla dream start --at 23:00 --agent claude --max-tokens 80000 --max-cost-usd 2 --dry-run
hyla dream ls
hyla dream report [run-id] --pane
hyla dream review [run-id] [--pane] [--json]
hyla dream replay <run-id> [task|index] [--agent codex]
hyla dream stop <run-id>

hyla wormhole pack ../transfer [--repo .] [--from <pane>] [--task "<task>"]
hyla wormhole open ./transfer ./new-project [--agent claude]

hyla swarm init "Auth Migration" --goal "Move sessions to JWT"
hyla swarm add api --role "Backend Engineer" --agent claude --files "internal/auth/*" "Implement JWT middleware"
hyla swarm add ui --role "Frontend Engineer" --agent codex --workspace worktree "Update login flow"
hyla swarm status
hyla swarm wait --mentions --timeout 20m
hyla swarm board --unread
hyla swarm send api "Use 15m token expiry"
hyla swarm overview --open
hyla swarm done "Auth migration shipped"

hyla factory start --issues 17,20 --agent claude --max-memory-mb 2048 --max-cpu-percent 300 --cmd "go test ./..." --auto-enqueue
hyla factory status <run-id>
hyla factory digest <run-id> --feishu-chat <chat-id>
```

See [Multi-Agent Arena & Cross-Review](./arena.md), [Parallel Universe](./universe.md), [Dream Mode](./dream.md), [Agent Wormhole](./wormhole.md), [Hyla Swarm](./swarm.md), [Merge Queue & Browser Verification Gate](./merge-queue.md), and [Guardrails, Deny-to-Teach & Overnight Factory](./factory.md).

## Configuration and setup

```sh
hyla config path                 # where the configuration file is
hyla config show                 # every key with its value
hyla config show --defaults      # every key as hyla comes
hyla config edit                 # open it in $EDITOR
hyla config check                # report unknown keys and bad values
hyla doctor                      # check this machine's Hyla, and what fixes it
hyla projects                    # list projects
hyla skill setup                 # teach coding agents to use hyla
hyla skill status
hyla skill show hyla
hyla skill show universe
hyla skill show dream
hyla skill show wormhole
hyla skill show pane-swarm
hyla do workspace.open           # open the AI Workspace
hyla daemon status|stop|restart  # manage hylad
hyla daemon install-service      # run hylad with the machine (systemd, launchd)
hyla daemon serve                # run hylad in the foreground, for a service manager
hyla clients                     # who is connected to hylad
hyla pets                        # the pets on the window's edge, the one shown first
hyla pets use <name|hyla|codex>  # show a pet: one in ~/.codex/pets, or hyla's
hyla pets install <pack.zip>     # install a Codex pet pack, a .codex-pet.zip
hyla pets rm <name>              # remove a pet hyla installed
```

`hyla doctor` checks the build, the configuration, hylad, its service, the plugins, the agents' skill and where the `hyla` command is, one line a check, each with what fixes it, and exits `1` when a check failed. `--json` prints the same for a script.

## Feishu

```sh
hyla feishu setup                # ask for the app's ID and secret, keep them, connect, and say what's next
hyla feishu status               # whether the bot is connected
hyla feishu test                 # check that Feishu knows the app
hyla feishu send <chat> <text…>  # send a message to a chat, by its ID
```

A Feishu chat drives the coding agent in the session it's bound to: `/new` starts one, `/use` binds an open one, and other text is a prompt. See [Feishu](./feishu.md).

## Other machines

Another machine is a session of the SSH project: the app adds it from the sidebar's **+** menu, `ssh` runs in the pane, and the CLI drives it like any other session (`hyla ls` lists it, `hyla send` types into it). Inside a pane, `hyla` talks to the hylad the pane runs against.

This machine as a host, reached two ways:

```sh
hyla tailcat status              # on or off, its port, its pair code
hyla tailcat enable 7400         # listen over a relay, on port 7400
hyla tailcat port 7473           # move the listener
hyla tailcat rotate              # a new key, and a new pair code
hyla tailcat code                # just the pair code (secret)
hyla tailcat disable

hyla p2p status                  # on or off, its port, its addresses, its password
hyla p2p enable 7400             # listen on this machine's network, on port 7400
hyla p2p port 7473               # move the listener
hyla p2p password                # a new password (secret)
hyla p2p disable
```

`hyla tailcat` reaches this machine by a pair code: WireGuard between the two machines, a relay only to find each other. `hyla p2p` reaches it by an address and a password on this machine's network. A pair code is not a password, and each command prints only its own.

For a phone:

```sh
hyla pocket code                 # the pair code HylaPocket connects with
hyla pocket qr                   # the same, as a QR code
hyla pocket tcp enable           # a tcp:// listener on this network instead,
hyla pocket addr                 #   with a password: its address
hyla pocket token                #   and the password
```

## Running app actions

Use `hyla actions` to list the app actions available through `hyla do`. It needs Remote Control, which is on by default in **Settings › Agents**.

```sh
hyla actions                     # list them
hyla do pane.split.right
hyla do pane.browser url=localhost:3000
hyla do sidebar.toggle
hyla do dream.open
hyla do swarm.open
```

## Viewing images

`hyla view` displays images in the terminal via the Kitty Graphics Protocol (PNG, JPEG, GIF, WebP, BMP, TIFF), automatically downscaling large images to fit the terminal while preserving aspect ratio.

```sh
hyla view photo.jpg              # fit to the terminal
hyla view -w 60 photo.jpg        # fit within 60 columns
hyla view --height 20 photo.jpg  # fit within 20 rows
hyla view -s 60x20 photo.jpg     # fit within 60×20 cells
hyla view --original icon.png    # display at native 1:1 pixel size
cat chart.png | hyla view        # read from stdin (or pass "-")
```

## Help and completions

```sh
hyla help                        # the commands, by group
hyla help new                    # what one command takes
hyla new --help                  # the same
hyla help all                    # every command with its flags
hyla help --markdown             # the reference, as Markdown
```

A command it does not know says so and exits `2`, rather than opening the app.

Completion comes from the same table of commands:

```sh
hyla completions zsh  > "${fpath[1]}/_hyla"            # zsh
hyla completions bash > /etc/bash_completion.d/hyla    # bash
hyla completions fish > ~/.config/fish/completions/hyla.fish
```

## Exit status

| Code | Meaning                              |
| ---- | ------------------------------------ |
| `0`  | OK                                   |
| `1`  | Failed                               |
| `2`  | Bad usage                            |
| `3`  | No such target, or an ambiguous one  |
| `4`  | hylad is unreachable                 |

Commands that wait for a program, `hyla wait --exit` and `--wait`, exit with the program's status instead, as does `hyla wait` when the pane's shell exits with an error. A wait that times out exits with `1`.

Add `--json` to `ls`, `status` and `projects` for machine-readable output, and `--no-header` to `status` for a row without the column names.
