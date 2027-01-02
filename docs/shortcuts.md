---
title: Keyboard Shortcuts
description: Hyla's default keyboard shortcuts and the action ids to rebind them.
---

# Keyboard Shortcuts

Rebind any of these in **Settings › Keyboard**, or with `keybind` in the [configuration file](./configuration.md#keyboard).

On Windows and Linux, <kbd>Ctrl</kbd> with a letter belongs to the shell (<kbd>Ctrl</kbd> <kbd>D</kbd>, <kbd>Ctrl</kbd> <kbd>R</kbd>, <kbd>Ctrl</kbd> <kbd>W</kbd>…), so Hyla's shortcuts add <kbd>Shift</kbd>, as Windows Terminal's do, or use <kbd>Alt</kbd>. A dash means the action has no shortcut there.

## Hyla

| Action                       | macOS                                  | Windows & Linux                               | Action id        |
| ---------------------------- | -------------------------------------- | --------------------------------------------- | ---------------- |
| Settings…                    | <kbd>⌘</kbd> <kbd>,</kbd>              | <kbd>Ctrl</kbd> <kbd>,</kbd>                  | `settings.open`  |
| Quit (sessions keep running) | <kbd>⌘</kbd> <kbd>Q</kbd>              | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>Q</kbd> |                  |
| Quit and End All Sessions…   | <kbd>⌘</kbd> <kbd>⌥</kbd> <kbd>Q</kbd> | –                                             | `app.quitAll`    |

## Session

| Action                      | macOS                                  | Windows & Linux                               | Action id           |
| --------------------------- | -------------------------------------- | --------------------------------------------- | ------------------- |
| New Session                 | <kbd>⌘</kbd> <kbd>T</kbd>              | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>T</kbd> | `session.new`       |
| New Session in Home         | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>T</kbd> | –                                             | `session.newHome`   |
| New Session in Worktree…     | <kbd>⌘</kbd> <kbd>⌥</kbd> <kbd>T</kbd> | –                                             | `session.newWorktree` |
| [AI Workspace](./agents.md) | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>I</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>I</kbd> | `workspace.open` |
| Multi-Agent Arena | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>A</kbd> | <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>A</kbd> | `arena.open` |
| Merge Queue | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>M</kbd> | <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>M</kbd> | `mq.open` |
| [Review Dreams](./dream.md) | – | – | `dream.open` |
| [Swarm Board](./swarm.md) | – | – | `swarm.open` |
| Open Project…               | <kbd>⌘</kbd> <kbd>O</kbd>              | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>O</kbd> | `project.open`      |
| Go to Session…              | <kbd>⌘</kbd> <kbd>P</kbd>              | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>P</kbd> | `palette.open`      |
| Jump to Session Needing You | <kbd>⌘</kbd> <kbd>J</kbd>              | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>J</kbd> | `session.attention` |
| Next Session                | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>]</kbd> | <kbd>Ctrl</kbd> <kbd>PgDn</kbd>               | `session.next`      |
| Previous Session            | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>[</kbd> | <kbd>Ctrl</kbd> <kbd>PgUp</kbd>               | `session.previous`  |
| Rename Session              | <kbd>⌘</kbd> <kbd>R</kbd>              | –                                             | `session.rename`    |
| Restart Pane                | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>R</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>R</kbd> | `pane.restart`      |
| Close                       | <kbd>⌘</kbd> <kbd>W</kbd>              | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>W</kbd> | `pane.close`        |
| Close Session               | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>W</kbd> | –                                             | `session.close`     |

<kbd>⌘</kbd> <kbd>1</kbd>–<kbd>9</kbd> (<kbd>Ctrl</kbd> <kbd>1</kbd>–<kbd>9</kbd> on Windows and Linux) go to the sidebar's sessions, and <kbd>Ctrl</kbd> <kbd>Tab</kbd> to the next one.

## Pane

| Action        | macOS                                  | Windows & Linux                                   | Action id          |
| ------------- | -------------------------------------- | ------------------------------------------------- | ------------------ |
| Split Right   | <kbd>⌘</kbd> <kbd>D</kbd>              | <kbd>Alt</kbd> <kbd>Shift</kbd> <kbd>=</kbd>      | `pane.split.right` |
| Split Down    | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>D</kbd> | <kbd>Alt</kbd> <kbd>Shift</kbd> <kbd>-</kbd>      | `pane.split.down`  |
| New Browser Pane | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>B</kbd> | <kbd>Alt</kbd> <kbd>Shift</kbd> <kbd>B</kbd>   | `pane.browser`     |
| Open Timeline Pane | <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>T</kbd> | <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>T</kbd> | `hyla.timeline.open` |
| Open Subagents Pane | <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>S</kbd> | <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>S</kbd> | `subagents.open` |
| Zoom Pane     | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>↩</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>Enter</kbd> | `pane.zoom`        |
| Prompt Box    | <kbd>⌘</kbd> <kbd>⇧</kbd> <kbd>U</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>U</kbd> | `prompt.toggle`   |
| Next Pane     | <kbd>⌘</kbd> <kbd>]</kbd>              | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>]</kbd>     | `pane.next`        |
| Previous Pane | <kbd>⌘</kbd> <kbd>[</kbd>              | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>[</kbd>     | `pane.previous`    |
| Pane Left     | <kbd>⌘</kbd> <kbd>⌥</kbd> <kbd>←</kbd> | <kbd>Alt</kbd> <kbd>←</kbd>                       | `pane.left`        |
| Pane Right    | <kbd>⌘</kbd> <kbd>⌥</kbd> <kbd>→</kbd> | <kbd>Alt</kbd> <kbd>→</kbd>                       | `pane.right`       |
| Pane Above    | <kbd>⌘</kbd> <kbd>⌥</kbd> <kbd>↑</kbd> | <kbd>Alt</kbd> <kbd>↑</kbd>                       | `pane.up`          |
| Pane Below    | <kbd>⌘</kbd> <kbd>⌥</kbd> <kbd>↓</kbd> | <kbd>Alt</kbd> <kbd>↓</kbd>                       | `pane.down`        |

## View

| Action         | macOS                     | Windows & Linux                               | Action id        |
| -------------- | ------------------------- | --------------------------------------------- | ---------------- |
| Toggle Left Sidebar | <kbd>⌘</kbd> <kbd>B</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>B</kbd> | `sidebar.toggle` |
| Toggle Side Panel | <kbd>⇧</kbd> <kbd>⌘</kbd> <kbd>E</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>E</kbd> | `side.toggle` |
| Toggle Changes | <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>G</kbd> | <kbd>Ctrl</kbd> <kbd>Shift</kbd> <kbd>G</kbd> | `changes.toggle` |
| Toggle Files (this fork opens the side panel) | <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>F</kbd> | <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>F</kbd> | `files.toggle` |
| Show/Hide Info | <kbd>⌥</kbd> <kbd>⌘</kbd> <kbd>I</kbd> | <kbd>Ctrl</kbd> <kbd>Alt</kbd> <kbd>I</kbd> | `info.toggle` |
| Bigger         | <kbd>⌘</kbd> <kbd>=</kbd> | <kbd>Ctrl</kbd> <kbd>=</kbd>                  | `text.bigger`    |
| Smaller        | <kbd>⌘</kbd> <kbd>-</kbd> | <kbd>Ctrl</kbd> <kbd>-</kbd>                  | `text.smaller`   |
| Actual Size    | <kbd>⌘</kbd> <kbd>0</kbd> | <kbd>Ctrl</kbd> <kbd>0</kbd>                  | `text.reset`     |
| Quick Terminal | <kbd>⌃</kbd> <kbd>`</kbd> | <kbd>Ctrl</kbd> <kbd>`</kbd> | `quickTerminal.toggle` |

## Quick terminal

The quick terminal drops over Hyla's panes, as wide as they are and half the window tall, starting at their top left, and goes back up when you press its shortcut again or click elsewhere. With Hyla's window hidden, minimized or on another space, it drops from the top of the screen instead. The zoom button in a pane's header grows the panel to the window's frame, lying over the window, and pressed again, takes it back to the size it came with. Its shortcut is <kbd>Control</kbd> <kbd>`</kbd>, as Ghostty's, and works in every app; give it another, or none, in **Settings › Keyboard**, or in the [configuration file](./configuration.md#keyboard):

```ini
keybind = global:ctrl+`=quickTerminal.toggle
```

It shows a session of its own, named Quick Terminal, which keeps running while it's hidden and after you quit Hyla, and which the sidebar lists with the others. When its shell exits, the next press starts a new one. **View › Quick Terminal** and the menu bar icon's menu open it too, and `hyla do quickTerminal.toggle` toggles it from a script.

On Wayland, the desktop binds the shortcut through the XDG desktop portal and may ask you to confirm it; desktops without the portal's global shortcuts can bind `hyla do quickTerminal.toggle` to a key in their own keyboard settings.
