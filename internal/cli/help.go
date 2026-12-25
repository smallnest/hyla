package cli

import (
	"fmt"
	"slices"
	"strings"

	"hyla/internal/build"
)

// A command of the hyla CLI, as `hyla help` and `hyla help <name>` print it,
// as completions offer it, and as `hyla help --markdown` writes the reference
// the docs carry. The code each name runs stays in cli.go's switches; this
// table is what the CLI says about itself, in one place.
type command struct {
	name    string
	aliases []string
	group   string
	summary string
	usage   string
	hidden  bool
}

// The order commands appear in, and their headings.
var commandGroups = []struct{ key, title string }{
	{"sessions", "Sessions"},
	{"panes", "Panes"},
	{"reading", "Reading, waiting and watching"},
	{"agents", "Agents"},
	{"browser", "Browser panes"},
	{"machine", "This machine as a host"},
	{"app", "The app"},
	{"service", "The daemon"},
}

var commands = []command{
	{
		name: "ls", aliases: []string{"list"}, group: "sessions",
		summary: "list sessions and their panes (--json)",
		usage: `hyla ls [--json]
    --json                      print the sessions as JSON`,
	},
	{
		name: "new", group: "sessions",
		summary: "start a session, printing its id",
		usage: `hyla new [options] [-- cmd…]
    -p, --project <name|id>     project to put it in (default: by directory)
    -n, --name <name>           name it
    -d, --dir <dir>             start it there (default: here)
    -f, --focus                 show it in the app
    -w, --wait                  wait for cmd to end, exit with its status
    -u, --url <url>             a browser showing url, not a shell
    --worktree <branch>         in a git worktree of its own, on a new branch
                                from the default branch
    --base <ref>                the branch to start it from instead
    --json                      print the session as JSON`,
	},
	{
		name: "rename", group: "sessions",
		summary: "name a session",
		usage:   `hyla rename <session> <name>`,
	},
	{
		name: "focus", group: "sessions",
		summary: "show a session (and pane) in the app",
		usage:   `hyla focus <target>`,
	},
	{
		name: "close", aliases: []string{"kill"}, group: "sessions",
		summary: "end a session, or a pane",
		usage: `hyla close <target>
    --remove-worktree           remove the session's own worktree too, and
                                its branch once merged
    --force                     even if that loses changes or commits`,
	},
	{
		name: "restart", group: "sessions",
		summary: "start an exited pane's shell again",
		usage:   `hyla restart <target>`,
	},
	{
		name: "status", group: "sessions",
		summary: "one target's status, as a row or JSON",
		usage: `hyla status [target] [--json] [--no-header]
    --json                      print the target as JSON
    --no-header                 leave out the column names`,
	},
	{
		name: "projects", group: "sessions",
		summary: "list projects (--json)",
		usage:   `hyla projects [--json]`,
	},
	{
		name: "history", group: "sessions",
		summary: "the agents' past conversations, to resume",
		usage: `hyla history [query] [-p project] [-n count] [--json]
    -p, --project <name|id>     only this project's conversations
    -n, --limit <count>         at most this many (default 20)
    --json                      print them as JSON`,
	},
	{
		name: "resume", group: "sessions",
		summary: "start a session resuming a conversation",
		usage: `hyla resume <conversation> [-f]
    -f, --focus                 show it in the app`,
	},

	{
		name: "split", group: "panes",
		summary: "start a pane beside a pane, printing its id",
		usage: `hyla split [target] [options] [-- cmd…]
    --right (default), --down, --left, --up
    -r, --ratio <0..1>          the new pane's share (default 0.5)
    -d, --dir <dir>             start it there (default: the pane's)
    -w, --wait                  wait for cmd to end, exit with its status
    -u, --url <url>             a browser showing url, not a shell`,
	},
	{
		name: "send", group: "panes",
		summary: "type text into a pane",
		usage: `hyla send <target> <text…>
    -e                          interpret \n \r \t \e \xHH escapes
    --enter                     press Enter after it`,
	},
	{
		name: "key", group: "panes",
		summary: "press keys in a pane",
		usage: `hyla key <target> <key…>
    keys: enter, tab, escape, up, down, left, right, backspace, ctrl+c, …`,
	},
	{
		name: "notify", group: "panes",
		summary: "flag the pane as needing you",
		usage:   `hyla notify [target] <message>`,
	},

	{
		name: "prompt", group: "reading",
		summary: "send text and Enter, wait, then print the screen",
		usage:   `hyla prompt <target> <text…>`,
	},
	{
		name: "read", aliases: []string{"capture"}, group: "reading",
		summary: "print a pane's screen",
		usage: `hyla read [target] [-a] [-n lines]
    -a, --all                   with the scrollback
    -n, --lines <count>         the last lines only`,
	},
	{
		name: "wait", group: "reading",
		summary: "wait for a pane to stop working",
		usage: `hyla wait [target] [--for idle,waiting,error,exited] [--timeout 10m]
    --for <statuses>            wait for one of these
    -t, --timeout <dur>         give up after this long
    -x, --exit                  wait for the command it started with to end,
                                and exit with its status`,
	},
	{
		name: "events", group: "reading",
		summary: "print what happens, a line an event",
		usage: `hyla events [target] [-p project] [--for statuses] [--json]
    event: panes changing status, sessions and panes starting and closing,
    agents' turns starting and ending, renames, moves to another project,
    notifications; until the target closes
    --for <statuses>            only panes going to these: idle, working,
                                waiting, error, exited
    --once                      exit after the first event (1 if the target
                                closes or the timeout comes first)
    -t, --timeout <dur>         stop watching after this long
    --json                      print each event as JSON`,
	},
	{
		name: "diff", group: "reading",
		summary: "the pane's git changes, as git diff prints them",
		usage: `hyla diff [target] [--turn | --branch] [path…]
    --turn                      since its agent last started working
    --branch                    since it left the default branch
    (nothing)                   since HEAD, untracked files too`,
	},

	{
		name: "report", group: "agents",
		summary: "report this program's status (OSC 7501)",
		usage: `hyla report <state> [message] [--kind k] [--progress n] [--app a] [--id i]
    state: idle, working, done, blocked, error, clear`,
	},
	{
		name: "skill", group: "agents",
		summary: "teach coding agents to use hyla",
		usage: `hyla skill setup|status|show|remove
    --agent <claude|codex|pi|opencode>   set up one agent only`,
	},
	{
		name: "feishu", group: "agents",
		summary: "drive the sessions from Feishu",
		usage:   `hyla feishu setup|status     (hyla feishu help)`,
	},
	{
		name: "goal", group: "agents",
		summary: "install Goal Workflow and start or resume a goal in an agent session",
		usage: `hyla goal install              run npx skills add smallnest/goal-workflow
  hyla goal status [--trust-project]    inspect skills, contract and checkpoints
    Review project scripts before allowing Python checkpoint checks.
  hyla goal setup               prepare the repository contract for approval
  hyla goal plan <goal…>        plan in chat
  hyla goal execute <goal…>     select a workflow and work on the goal
  hyla goal resume [--runner loop|graph]
    setup, plan, execute and resume accept --agent codex|claude (default codex)
    and --dry-run to print session arguments without starting the agent.`,
	},
	{
		name: "evolve", group: "agents",
		summary: "test successive Go optimizations and keep the best patch",
		usage: `hyla evolve [./pkg] --bench BenchmarkName [--goal latency|bytes|allocs|binary]
    [--generations 3] [--duration 30m] [--agent 'codex exec --sandbox workspace-write']
    [--agents 'claude -p --output-format json;;codex exec'] [--budget 10] [--price 3]
    [--fuzz FuzzName] [--fuzztime 10s] [--out new-directory] [--json]
    Runs the package tests, the race detector and an optional fuzz target, then
    compares three samples of one top-level benchmark. Starts at HEAD. Each
    generation asks every agent (--agent and --agents, separated by ;;) in
    parallel and keeps the best candidate. --budget caps estimated agent spend
    in US dollars; --price is dollars per million tokens for agents that report
    tokens but no cost. --goal binary measures the compiled test binary size.
    Charges may apply. Writes report.json and, on improvement, best.patch.
    Never applies the patch.`,
	},
	{
		name: "dream", group: "agents",
		summary: "explore a committed project overnight in isolated worktrees",
		usage: `hyla dream start [--repo dir] [--agent claude] [--modes quality,testing]
    [--cmd check] [--max-minutes 45] [--max-parallel 1]
    [--max-output-kb 4096] [--max-repeat-errors 5] [--dry-run] [--json]
    Modes: quality, testing, performance, architecture, feature, wild.
    Limits apply per agent. The optional check has a separate five-minute limit.
    Use --dry-run to see prompts without starting agents. No automatic merge.
  hyla dream ls [--json]
  hyla dream report [id] [--pane]      morning report: found, fixed, failed
  hyla dream review [id] [--pane]      Review Dreams: per-task verdict and changed files
  hyla dream replay <id> [task|index] [--agent name] [--prompt text] [--focus]
    Retry a dream task in a fresh worktree with another agent, beside the
    original experiment's record in a file pane.
  hyla dream stop <id>`,
	},
	{
		name: "universe", group: "agents",
		summary: "preview live Arena worktrees side by side in a browser",
		usage: `hyla universe start [--agents a,b] [--test cmd] <prompt…>
  hyla universe preview <id> --cmd 'npm run dev -- --host 127.0.0.1 --port {port}'
        [--test cmd] [--pane]
    Run a trusted foreground server in each worktree. Open the printed URL.
    The page shows a live metrics panel (tests, memory, latency, changes) and
    has Compare a request and Combine forms. --test runs the check in each
    lane for the panel. --pane opens the page in a Hyla browser pane.
    Sync is optional. Ctrl+C stops the servers. Use local test data.
  hyla universe combine <id> <what to take from which lane…> [--agent claude]
    Start an agent that synthesizes a fourth version from the existing lanes.
  hyla universe <ls|status|test|pick|close> [args…]   see hyla help arena`,
	},
	{
		name: "arena", group: "agents",
		summary: "race multiple coding agents in isolated worktrees",
		usage: `hyla arena <start|ls|status|test|pick|close> [args…]
    start [--agents a,b] [--test cmd] <prompt…>
    ls                          list active and past arenas
    status <id>                 show contestants, diff stats, and test status
    test <id> [-- cmd…]         run checks concurrently across all contestants
    pick <id> <winner>          merge the winner into base and clean up
    close <id> [--force]        discard an arena and its worktrees`,
	},
	{
		name: "review", group: "agents",
		summary: "adversarial code review by another agent in a split pane",
		usage: `hyla review [target] [--reviewer agent] [--branch|--turn] [--down|--right] [-f]
    --reviewer <agent>          pick a specific reviewer (default: different installed agent)
    --branch                    review full branch diff against main/master
    --turn                      review unstaged working tree diff`,
	},
	{
		name: "mq", group: "agents",
		summary: "local merge queue with anti-cheat diff guard",
		usage: `hyla mq <add|ls|run|approve|reject|remove|clear> [args…]
    add [target] [--check cmd] [--flow flow.json]
    ls [--repo path]            list queued, bounced, and landed lanes
    run [--train 4] [--check cmd] [--browser pane] [--feishu-chat id]
    approve <lane-id>           approve a flagged lane and requeue it
    reject <lane-id> [reason]   reject a flagged lane
    remove <lane-id>            remove a lane from the queue
    clear                       remove landed and rejected lanes`,
	},
	{
		name: "claim", group: "agents",
		summary: "reserve file paths and warn/block concurrent agent edits",
		usage: `hyla claim <add|ls|release|check> [args…]
    add <pattern> [--target pane] [--mode warn|block] [--reason text] [--ttl sec]
    ls [--repo path]            list active path claims
    release <claim-id>          release an active claim
    check <path> [--pane id]    check path against active claims`,
	},
	{
		name: "clash", group: "agents",
		summary: "detect cross-branch conflicts in a disposable trial merge",
		usage:   `hyla clash check [--repo path] [--base branch] [--branches a,b] [--cmd cmd]`,
	},
	{
		name: "checkpoint", group: "agents",
		summary: "time-travel snapshots per turn: list, create, restore, or fork",
		usage: `hyla checkpoint <ls|create|restore|fork|cherry-pick|rebase|bisect|replay|blame> [args…]
    ls [--target pane|repo]     list checkpoints (newest first)
    create [--target pane|dir] [--label text]
    restore <id> [--force]      restore working tree (saves pre-restore backup)
    fork <id> [--branch name]   open an isolated worktree session from checkpoint
    cherry-pick <id> [--target pane|dir]   apply one turn's changes to a working tree
    rebase <to> [--from id] [--base rev] [--branch name]   replay a segment on a new base
    bisect [--target pane|dir] [--from id] [--to id] --cmd 'test' [--timeout 5m]
                                find the first checkpoint where the check fails
    replay <id> [--agent name] [--prompt text] [--branch name]
                                retry a recorded instruction in a worktree with an agent pane
    blame <file>[:line] [--target pane|dir]  link a line to its checkpoint, instruction and session`,
	},
	{
		name: "rule", group: "agents",
		summary: "append guardrail rules into AGENTS.md or .hyla/rules.md",
		usage:   `hyla rule add <reason> [--dir path] [--file path] [--dest agents|hyla]`,
	},
	{
		name: "factory", group: "agents",
		summary: "run overnight autonomous issue workers with runaway circuit-breaker",
		usage: `hyla factory <start|ls|status|stop|digest> [args…]
    start [--issues 17,20] [--task prompt] [--agent claude] [--cmd cmd] [--auto-enqueue]
    ls                          list factory runs
    status <run-id>             inspect per-task status and circuit-breaker trips
    stop <run-id>               stop an active factory run
    digest <run-id> [--feishu-chat id]`,
	},
	{
		name: "handoff", group: "agents",
		summary: "hand off a pane's context to another agent or pane",
		usage: `hyla handoff [from] [--to <agent>] [--to-pane <pane>] [--direction right|down] [prompt…]
    Extracts a concise markdown brief from the source pane's timeline, git changes,
    and session context board, then starts or feeds the target agent pane.`,
	},
	{
		name: "context", group: "agents",
		summary: "share notes and decisions across panes in a session",
		usage: `hyla context <set|note|ls|get|rm|clear|auto|delta> [args…]
    set <key> <content…> [--files a,b]
    note <content…> [--files a,b]
    ls                          list shared entries in this session
    get <key>                   print one entry
    rm <key>                    remove an entry
    clear                       clear the session's context board
    auto <on|off>               toggle automatic turn-summary sync`,
	},

	{
		name: "browser", group: "browser",
		summary: "drive a browser pane's page",
		usage: `hyla browser [target] <command> [args…]
    the target is a browser pane, or a session, for its browser
    (default: this session's); needs Remote Control, in Settings › Agents
    open <url>                  go to a page, and wait for it to load
    back, forward, reload       and wait for the page to load
    text [selector]             print the page's text, or an element's
    html [selector]             print the page's HTML, or an element's
    snapshot [selector]         roles, names, and a ref for each element
    click <selector>            click an element
    type <selector> <text…>     type text into a field (--enter: then Enter)
    wait [selector] [--text t]  wait for an element, the text, or the page
    eval <js…>                  run JavaScript, print its value
    screenshot [-o file.png]    save a picture of the page, print where
    cookies save [file]         save the browser's cookies
    cookies load <file>         load cookies
    record start|stop|status    record actions into a replayable JSON flow
    replay <flow.json>          replay a flow without an LLM and compare baselines
    --ref <ref>                 a snapshot's element, in place of a selector
    --domain <domain>           cookies of a site and its subdomains
    -t, --timeout <dur>         how long to wait (default 10s)`,
	},

	{
		name: "beacontower", aliases: []string{"beacon"}, group: "machine",
		summary: "encrypted self-hosted relay access, by pair code",
		usage: `hyla beacontower status|enable [relay-url] [--token <secret>]|disable|relay <url>|code [--qr]|rotate
    status                      whether hylad listens, which relay it uses,
                                and this machine's pair code
    enable [relay-url]          listen over beacontower:// using the configured
                                (or supplied) relay URL
    disable                     stop listening
    relay <url> [--token <tok>] set the relay URL (host:port, tls://, ws://, wss://)
                                and optional access token (--clear-token to remove)
    code [--qr]                 print the pair code (secret; --qr draws QR code)
    rotate                      make a new key and pair code`,
	},
	{
		name: "tailcat", group: "machine",
		summary: "peer-to-peer access, by pair code",
		usage: `hyla tailcat status|enable [port]|disable|port <port>|rotate|code
    status                      whether hylad listens, on which port and with
                                which pair code
    enable [port]               listen over tailcat (default port 7473)
    disable                     stop listening
    port <port>                 move the listener
    rotate                      a new key, and a new pair code
    code                        print the pair code (secret)
    tailcat is WireGuard between two machines, a relay only to find each
    other; the machines reached by an address and a password are p2p`,
	},
	{
		name: "p2p", group: "machine",
		summary: "reach this machine on its network, by address and password",
		usage: `hyla p2p status|enable [port]|disable|port <port>|password
    status                      whether hylad listens, on which port, by
                                which addresses and with which password
    enable [port]               listen on this machine's network (default
                                port 7473), making a password if none
    disable                     stop listening
    port <port>                 move the listener
    password                    a new password, and print it (secret)
    the other way to reach a machine is hyla tailcat, by a pair code`,
	},
	{
		name: "pocket", group: "machine",
		summary: "this machine as a host for HylaPocket on a phone",
		usage: `hyla pocket enable|disable|code|qr
    the phone reaches this machine over the tailcat listener (hyla tailcat), or over
    the BeaconTower one (hyla beacontower), and the code it scans is that
    listener's pair code: one secret, address and admission both
    code                        print the pair code (secret): tailcat's, or
                                BeaconTower's if tailcat has no listener, or
                                both, each on its own line
    qr                          the same, and the QR code drawn
    beacon [--qr]               the BeaconTower code alone (secret), as qr shows
                                it, even before hylad listens over BeaconTower
    hyla pocket tcp enable|disable [address:port]
                                listen on this machine's network instead, with
                                a password: Hyla or HylaPocket connects by the
                                address (secret)
    hyla pocket addr|token      where it listens, and the password`,
	},
	{
		name: "pets", group: "machine",
		summary: "the pet on the window's edge",
		usage: `hyla pets [ls]                the pets Hyla shows
    hyla pets install <pack>    a Codex pet pack: a .codex-pet.zip, or a pet's
                                directory as ~/.codex/pets has them;
                                --builtin installs hyla's pets
    hyla pets use <name|hyla|codex>
                                show it on the window's edge
    hyla pets rm <name>         remove an installed pet`,
	},
	{
		name: "plugin", aliases: []string{"plugins"}, group: "app",
		summary: "manage Hyla plugins and .hylapkg packages",
		usage: `hyla plugin ls [--json]         list installed, linked, and built-in plugins
    hyla plugin init [--template pack|go|ts-webview] [--id <id>] [dir]
                                scaffold a new plugin project
    hyla plugin pack <dir> [-o <out.hylapkg>]
                                package a plugin directory into a .hylapkg archive
    hyla plugin install <pkg|dir> [--grant-all] [--no-enable]
                                install a .hylapkg package or directory
    hyla plugin link <dir> [--grant-all]
                                link a local plugin directory for development
    hyla plugin dev <dir> [--grant-all]
                                link and auto-reload hylad on file changes
    hyla plugin enable|disable <id>
                                enable or disable an installed plugin
    hyla plugin rm <id> [--purge]
                                remove a plugin (--purge deletes config/secrets/data)
    hyla plugin permissions <id> [grant|revoke <scope…>|--all]
                                inspect or update granted permission scopes
    hyla plugin logs <id> [-n <lines>]
                                print recent plugin process logs`,
	},

	{
		name: "do", group: "app",
		summary: "run an action of the app, as its menus do",
		usage: `hyla do <action> [key=value…]
    needs Remote Control, in Settings › Agents; hyla actions lists them`,
	},
	{
		name: "actions", group: "app",
		summary: "list the actions hyla do runs",
		usage:   `hyla actions`,
	},
	{
		name: "view", group: "app",
		summary: "display an image in the terminal (Kitty graphics)",
		usage: `hyla view [options] <image… | ->
    -w, --width <cols>          max width in columns
    --height <rows>             max height in rows
    -s, --size <WxH>            max size in columns×rows (e.g. 60x20, 60, x20)
    --original                  display at native pixel size without fitting`,
	},
	{
		name: "config", group: "app",
		summary: "the configuration file",
		usage: `hyla config path|show|edit|check
    path                        where it is
    show [--defaults]           every key with its value
    edit                        open it in $EDITOR
    check                       report keys it does not know`,
	},
	{
		name: "doctor", group: "app",
		summary: "check this machine's Hyla, and say what is wrong",
		usage: `hyla doctor [--json]
    --json                      print the checks as JSON`,
	},

	{
		name: "sync", group: "app",
		summary: "keep this machine's configuration the same as the others'",
		usage: `hyla sync [now|status|push|pull|set <key> <value>|off]
    now                         sync now, as the app does at launch
    status                      where it syncs, and how far it got
    push | pull                 one way, whatever the two sides did
    set <key> <value>           a setting, by its dotted name:
                                backend (webdav|s3|github), passphrase, auto,
                                webdav.url|user|password,
                                s3.endpoint|bucket|prefix|region|accessKey|secretKey,
                                github.repo|path|branch|token
    off                         stop syncing (the server keeps what it has)

The snapshot on the server is sealed with the passphrase: the server holds
ciphertext alone, and no passphrase opens it.`,
	},

	{
		name: "update", group: "app",
		summary: "check for a newer Hyla now, and update what this install updates",
		usage: `hyla update [--json]

In the desktop app, it asks the app to check its update feed now: the
app's updater window shows the check, downloads what it finds and offers
to relaunch, as a menu check does. In the server build, it is hyla
daemon update: it downloads the server archive, checks its signature and
installs it in place; hylad runs it as it restarts.`,
	},
	{
		name: "profile", group: "app",
		summary: "save, list and load profiles of this machine's state",
		usage: `hyla profile list [--json]
hyla profile save <name> [--force]
hyla profile save --file <path> [--name <name>] [--force]
hyla profile load <name|--file path> [--yes]
hyla profile import <path> [--name <name>] [--yes] [--force]
hyla profile export <name> <path> [--yes] [--force]
hyla profile rename <from> <to>
hyla profile delete <name> [--yes]
hyla profile previous [--yes]

A profile holds this machine's settings, preferences, projects, sessions
and pane layouts, agent conversation IDs and plugin enable state, config
and secrets. Terminal scrollback, agent history and plugin data are not
included. Saving and loading need the running Hyla or hylad; loading ends
current running programs and keeps the state before it as the previous
restore point.`,
	},
	{
		name: "daemon", group: "service",
		summary: "the daemon that keeps the sessions",
		usage: `hyla daemon status|stop|restart|update [version]
    goroutines                  every goroutine's stack, for a hylad that
                                does not answer
    stop --force                kill a hylad that does not stop
    serve [--listen tailcat://:7473] [--listen beacontower://]…
                                run hylad in the foreground, never idle, as
                                a service does
    install-service|uninstall-service
                                run hylad with the machine (systemd, launchd)
    update [version]            update the server build of Hyla`,
	},

	{
		name: "help", aliases: []string{"--help", "-h"}, group: "service",
		summary: "this page, a command's usage, or the reference",
		usage: `hyla help [command|all] [--markdown]
    hyla help                   the commands, by group
    hyla help <command>         what one command takes
    hyla help all               every command with its flags
    hyla help --markdown        the reference as Markdown
    hyla <command> --help       the same as hyla help <command>`,
	},
	{
		name: "completions", group: "service",
		summary: "a completion script for a shell",
		usage: `hyla completions <zsh|bash|fish>
    hyla completions zsh > "${fpath[1]}/_hyla"`,
	},
	{
		name: "version", aliases: []string{"--version"}, group: "service",
		summary: "print the version",
		usage:   `hyla version`,
	},

	// Kept for the agent hooks and the Feishu bot, which call them; not
	// something a person runs.
	{name: "hook", group: "agents", hidden: true, summary: "agent hooks", usage: `hyla hook …`},
	{name: "answer", group: "agents", hidden: true, summary: "answer a Feishu turn", usage: `hyla answer …`},
}

// lookupCommand finds a command by name or alias.
func lookupCommand(name string) *command {
	for i := range commands {
		c := &commands[i]
		if c.name == name || slices.Contains(c.aliases, name) {
			return c
		}
	}
	return nil
}

// visibleNames is the names and aliases completions offer: the ones help
// shows.
func visibleNames() []string {
	var out []string
	for _, c := range commands {
		if c.hidden {
			continue
		}
		out = append(out, c.name)
		out = append(out, c.aliases...)
	}
	return out
}

// commandNames is every name and alias the CLI takes, for main to tell a
// command from the app's own arguments.
func commandNames() []string {
	var out []string
	for _, c := range commands {
		out = append(out, c.name)
		out = append(out, c.aliases...)
	}
	return out
}

// wantsHelp reports whether a command was asked about itself, as in
// `hyla new --help`.
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "--help" || a == "-h" {
			return true
		}
	}
	return false
}

const helpFooter = `A target is a session or a pane: an id, a prefix of it, or a session's name;
a session stands for its focused pane. Inside hyla, $HYLA_PANE and
$HYLA_SESSION name the pane and session a command runs in, the default target.

Exit status: 0 ok, 1 failed, 2 bad usage, 3 no such target (or an ambiguous
one), 4 hylad unreachable.`

// printHelp prints `hyla help`, `hyla help <command>`, `hyla help all`, or
// the Markdown reference.
func printHelp(args []string) error {
	for _, a := range args {
		if a == "--markdown" {
			return printReference()
		}
	}
	what := ""
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			what = a
		}
	}
	if what != "" && what != "all" {
		c := lookupCommand(what)
		if c == nil {
			return usageErr("no command %q: hyla help lists them", what)
		}
		printCommand(*c)
		return nil
	}
	if what == "all" {
		for _, c := range commands {
			if c.hidden {
				continue
			}
			printCommand(c)
		}
		fmt.Println()
		fmt.Println(helpFooter)
		return nil
	}

	fmt.Println("hyla — terminal sessions that keep running, for you and your agents")
	fmt.Println()
	if !build.Server {
		fmt.Println("Usage: hyla [command] [options]; with none, open the app.")
	} else {
		fmt.Println("Usage: hyla <command> [options]")
	}
	for _, g := range commandGroups {
		fmt.Printf("\n%s:\n", g.title)
		for _, c := range commands {
			if c.hidden || c.group != g.key {
				continue
			}
			fmt.Printf("  %-24s %s\n", nameWithAliases(c), c.summary)
		}
	}
	fmt.Println()
	fmt.Println("hyla help <command> for what one takes, hyla help all for every flag.")
	fmt.Println()
	fmt.Println(helpFooter)
	return nil
}

// nameWithAliases is a command's name and the other names it answers to, as
// the list shows them: the ones that read as commands, not as flags.
func nameWithAliases(c command) string {
	var also []string
	for _, a := range c.aliases {
		if !strings.HasPrefix(a, "-") {
			also = append(also, a)
		}
	}
	if len(also) == 0 {
		return c.name
	}
	return c.name + " (" + strings.Join(also, ", ") + ")"
}

// printCommand prints one command's usage.
func printCommand(c command) {
	fmt.Println(c.usage)
	aliases := ""
	for _, a := range c.aliases {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if aliases != "" {
			aliases += ", "
		}
		aliases += a
	}
	if aliases != "" {
		fmt.Printf("\nalso: %s\n", aliases)
	}
	fmt.Println()
}

// printReference prints every command as Markdown, for the docs.
func printReference() error {
	fmt.Println("## Commands")
	fmt.Println()
	fmt.Println("`hyla help <command>` prints the same as one line below.")
	for _, g := range commandGroups {
		fmt.Printf("\n### %s\n", g.title)
		for _, c := range commands {
			if c.hidden || c.group != g.key {
				continue
			}
			first, rest, _ := strings.Cut(c.usage, "\n")
			fmt.Println()
			fmt.Printf("- `%s` — %s\n", first, c.summary)
			for _, line := range strings.Split(rest, "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				fmt.Printf("  - `%s`\n", line)
			}
		}
	}
	fmt.Println()
	fmt.Println(helpFooter)
	return nil
}

// The subcommands a completion offers after each command that has them.
var subcommands = map[string][]string{
	"daemon":      {"status", "goroutines", "stop", "restart", "update", "serve", "install-service", "uninstall-service"},
	"config":      {"path", "show", "edit", "check"},
	"profile":     {"list", "save", "load", "import", "export", "rename", "delete", "previous"},
	"pocket":      {"enable", "disable", "code", "qr", "beacon", "tcp", "addr", "token"},
	"beacontower": {"status", "enable", "disable", "relay", "code", "rotate"},
	"beacon":      {"status", "enable", "disable", "relay", "code", "rotate"},
	"tailcat":     {"status", "enable", "disable", "port", "rotate", "code"},
	"p2p":         {"status", "enable", "disable", "port", "password"},
	"pets":        {"ls", "install", "use", "rm"},
	"skill":       {"setup", "status", "show", "remove"},
	"feishu":      {"setup", "status"},
	"completions": {"zsh", "bash", "fish"},
	"browser":     {"open", "back", "forward", "reload", "text", "html", "snapshot", "click", "type", "wait", "eval", "screenshot", "cookies", "record", "replay"},
	"goal":        {"install", "status", "setup", "plan", "execute", "resume"},
	"dream":       {"start", "ls", "report", "stop"},
	"universe":    {"start", "ls", "status", "test", "preview", "pick", "close"},
	"arena":       {"start", "ls", "status", "test", "pick", "close"},
	"mq":          {"add", "ls", "run", "approve", "reject", "remove", "clear"},
	"claim":       {"add", "ls", "release", "check"},
	"clash":       {"check"},
	"checkpoint":  {"ls", "create", "restore", "fork", "cherry-pick", "rebase", "bisect", "replay", "blame"},
	"rule":        {"add"},
	"factory":     {"start", "ls", "status", "stop", "digest"},
}

// completionsCmd prints a completion script for a shell: the commands of the
// table, and the subcommands above, so the script follows the CLI.
func completionsCmd(args []string) error {
	if len(args) != 1 {
		return usageErr("hyla completions <zsh|bash|fish>")
	}
	switch args[0] {
	case "zsh":
		fmt.Println("#compdef hyla")
		fmt.Println("# hyla completions zsh > \"${fpath[1]}/_hyla\"")
		fmt.Println("_hyla() {")
		fmt.Println("  local -a cmds")
		fmt.Printf("  cmds=(%s)\n", strings.Join(visibleNames(), " "))
		fmt.Println("  if (( CURRENT == 2 )); then")
		fmt.Println("    _describe 'command' cmds")
		fmt.Println("    return")
		fmt.Println("  fi")
		fmt.Println("  case $words[2] in")
		for _, c := range commands {
			if subs := subcommands[c.name]; len(subs) > 0 {
				fmt.Printf("    %s) _values '%s' %s ;;\n", c.name, c.name, strings.Join(subs, " "))
			}
		}
		fmt.Println("  esac")
		fmt.Println("}")
		fmt.Println("compdef _hyla hyla")
	case "bash":
		fmt.Println("# hyla completions bash > /etc/bash_completion.d/hyla")
		fmt.Println("_hyla() {")
		fmt.Println("  local cur=\"${COMP_WORDS[COMP_CWORD]}\"")
		fmt.Println("  if [ \"$COMP_CWORD\" -eq 1 ]; then")
		fmt.Printf("    COMPREPLY=( $(compgen -W \"%s\" -- \"$cur\") )\n", strings.Join(visibleNames(), " "))
		fmt.Println("    return")
		fmt.Println("  fi")
		fmt.Println("  case \"${COMP_WORDS[1]}\" in")
		for _, c := range commands {
			if subs := subcommands[c.name]; len(subs) > 0 {
				fmt.Printf("    %s) COMPREPLY=( $(compgen -W \"%s\" -- \"$cur\") ) ;;\n", c.name, strings.Join(subs, " "))
			}
		}
		fmt.Println("  esac")
		fmt.Println("}")
		fmt.Println("complete -F _hyla hyla")
	case "fish":
		fmt.Println("# hyla completions fish > ~/.config/fish/completions/hyla.fish")
		fmt.Println("complete -c hyla -f")
		for _, c := range commands {
			if c.hidden {
				continue
			}
			fmt.Printf("complete -c hyla -n '__fish_use_subcommand' -a %s -d '%s'\n", c.name, strings.ReplaceAll(c.summary, "'", ""))
		}
		for _, c := range commands {
			if subs := subcommands[c.name]; len(subs) > 0 {
				for _, sub := range subs {
					fmt.Printf("complete -c hyla -n '__fish_seen_subcommand_from %s' -a %s\n", c.name, sub)
				}
			}
		}
	default:
		return usageErr("%s is no shell: hyla completions zsh|bash|fish", args[0])
	}
	return nil
}
