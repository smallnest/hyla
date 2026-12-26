---
title: Sessions & Projects
description: How Hyla groups terminal sessions by project and keeps them running in hylad.
---

# Sessions & Projects

Hyla organizes your work in two levels: projects (folders) hold sessions (tasks), and every session keeps running in hylad until you close it.

**Default** is the home folder's project. It comes first in the sidebar whatever order you drag projects into, its sessions start in `~`, and Hyla opens on its latest session, starting one when it has none.

![Hyla's window: projects and their sessions in the sidebar, and the selected session's terminal on the right](./images/sessions-window-en.jpg)

*Projects hold the day's sessions, and the sidebar says what each one is doing.*

## Sessions

A **session** is a unit of work: one task, one agent, one long-running process.

While an agent runs, its own mark sits before the session's name — Claude Code's, Codex's, OpenCode's, DeepSeek Harness's, and the rest — so a glance down the sidebar tells which agent is working where. A session running no agent shows none, and neither does an agent whose makers drew no mark. It holds one or more [panes](./panes.md), each running a shell or a program.

| Action                     | Shortcut                                     |
| -------------------------- | -------------------------------------------- |
| New session                | <kbd>⌘</kbd> <kbd>T</kbd>                    |
| New session in home folder | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>T</kbd>       |
| Go to session…             | <kbd>⌘</kbd> <kbd>P</kbd>                    |
| Jump to session needing you | <kbd>⌘</kbd> <kbd>J</kbd>                   |
| Next / previous session    | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>]</kbd> / <kbd>[</kbd> |
| Rename session             | <kbd>⌘</kbd> <kbd>R</kbd>                    |
| Close session              | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>W</kbd>       |

Name sessions after their task, such as `fix-login-redirect` or `review-pr-42`, so you can find them in the sidebar and target them from the [CLI](./cli.md).

### Where a new session starts

The `new-session-directory` setting picks the folder:

- `current` (default): the directory of the session you're in
- `project`: the project's root folder
- `home`: your home folder

### How an unnamed session is named

Until you or an agent name a session, the `session-name` setting (**Name sessions after** in Settings) picks what the sidebar shows:

- `focused` (default): the title of the program in the pane you're in. A pane running only its shell defers to the pane that needs you most.
- `lead`: the title of the program in the pane that needs you most, such as an agent that's working or waiting on you
- `folder`: the first pane's folder, whatever runs in it

![The sidebar, up close: a project, its sessions, their branches and statuses.](./images/sessions-sidebar-en.jpg)

*The sidebar, up close: a project, its sessions, their branches and statuses.*

## Projects

A **project** is a folder. Hyla groups sessions under their project in the sidebar. Open one with <kbd>⌘</kbd> <kbd>O</kbd>, drag folders from your file manager into the sidebar, or let `hyla new` pick it by the directory a session starts in. Dropping folders opens one session per unique project; folders already registered reuse their project. Native folder drops always open on This Computer, even when a remote session is selected. Files and inaccessible folders are rejected. On macOS, file packages such as `.app` bundles are rejected too, matching the Open Project folder picker.

```sh
hyla projects            # list projects
hyla new -p my-app       # start a session in a project by name
```

### Hidden projects

Right-click a project's name and choose **Hide Project**: the project leaves the sidebar with its sessions, and **Hidden Projects** appears folded at the sidebar's bottom. A click on its heading opens it, listing what you hid, each with **Show Project** in its context menu, which puts the project back. A click on the row alone changes nothing, so a stray click never brings a project you meant to keep away back. The section goes once nothing is left in it. Its sessions keep running, and the command palette still finds them.

A hidden project stays hidden when you start a session of it or open the app again. The **SSH Hosts** and **K8s Pods** projects have no **Hide Project**.

### SSH hosts

The sidebar's **+** offers **Add SSH Host**. Type an address as ssh takes it, such as `root@example.com:2222`, and a name (the address's host by default): Hyla opens a terminal running `ssh` to that machine. It is ssh in a terminal like any other, with your `~/.ssh/config`, keys and agent; the machine needs an SSH server and nothing else, no Hyla.

All the machines live in one project, **SSH Hosts**, with the host's icon. Each row is a machine, its name over the address ssh runs to; a click shows its terminal, or starts one. The project's **+**, or **Add SSH Host** in the sidebar's **+** menu, adds another machine, and a right-click removes one.

### K8s pods

The sidebar's **+** offers **Add K8s Pod** too. Type a command as kubectl exec takes it, such as `kubectl exec -it web-0 -n prod -- /bin/bash`: Hyla opens a terminal running it on this computer, with your kubeconfig, and names the pod from the command.

The pods live in one project, **K8s Pods**, with the Kubernetes icon. Each row is a pod, its name over its command; a click shows its terminal, or starts one, **+** adds another, and a right-click removes one.

## hylad

Sessions run in **hylad**, a daemon that the app starts on demand. Hyla is a window onto hylad:

- Quitting Hyla leaves every session running.
- Opening Hyla again shows every session as it was, scrollback included.
- After hylad itself restarts, such as after a reboot, Hyla starts your sessions again in their directories. Turn this off with `restore-sessions = false`.
- A pane that was running Claude Code, Codex, Pi, Pigo, OpenCode or DSH resumes its conversation, as the agent's own resume option would, once [Hyla's skill](./agents.md#install-the-skill) is set up for that agent. Other programs don't start again unasked: their pane comes back at a shell. Turn this off with `resume-agents = false`.

```sh
hyla daemon status       # is hylad running?
hyla daemon restart      # restart it (sessions start again)
hyla daemon stop         # stop it and end every session
```

### Quitting

Quitting Hyla keeps the sessions running, so that opening it again shows them, as they were. To have quitting end them, as **Quit and End All Sessions…** does, set `quit-ends-sessions = true`. Then every quit ends this machine's sessions and their programs, and stops hylad. This applies to the close button, ⌘Q and the menu. Hyla asks first while a program runs, as `confirm-close` says. Sessions on other machines keep running.

```ini
quit-ends-sessions = true
```

## Past conversations

Hyla remembers the conversations of Claude Code, Codex, Pi, Pigo, OpenCode, Antigravity and DeepSeek Harness that ran in its panes, once [Hyla's skill](./agents.md#install-the-skill) is set up for the agent, so you can pick one up after its session is closed.

- <kbd>⌘</kbd> <kbd>P</kbd> lists the last few under **Recent Conversations**, and finds older ones as you type.

Picking one starts a session in the directory and project it ran in, under the name its session had, and resumes it as the agent's own resume option would. A conversation a pane still runs takes you to that pane instead. Each conversation shows by its session's name, else by its title: Claude Code's own, or what the agent showed as the pane's title.

hylad keeps the last 200, in `conversations.json` beside its state, and each host keeps its own.

```sh
hyla history             # the conversations, the last to run first
hyla history login       # those matching "login"
hyla resume 13b9         # resume one by its id, a prefix of it, or its name
```

### Ended sessions

Turn on Settings › General › **Session history**, or `session-history = true`, to list the conversations no pane runs now at the bottom of the sidebar. A conversation leaves the list [when it runs again](#past-conversations), from any of the places that resume it. **Ended** shows the five newest. Click its header to unfold it, or **Show all** to list them all. Ended keeps the last 50 of each host. The conversations of your other hosts are among them, tagged with the host name.

- Click one to start a session in its folder and project, under its session name, that resumes the conversation, as the palette does.
- Hover over a conversation and click the archive button. The conversation moves to **Archived**.
- Right-click a conversation to resume, archive, or delete it. You can also copy its id or folder, or show its folder. Right-click **Ended** to archive them all, or **Archived** to delete them all. Deleting a conversation only removes it from Hyla. The agent keeps its own files.
