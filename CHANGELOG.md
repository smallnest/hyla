# Changelog

This is smallnest's fork of Kero, which Hyla was called. A fork release
takes a number above upstream's, so it never takes an upstream tag's
number; the notes of the upstream releases it includes follow its own.

## 3.55.4

- With automatic sync enabled, Hyla syncs settings 30 seconds after your last change, even when the window is idle. Changes due during a sync run as soon as it finishes.
- Visible terminals reconnect after you change settings that require a new connection. A delayed close request for a pane that has already disappeared leaves the remaining pane open.
- Find in a browser pane keeps what you type and selects the previous query when you reopen it.

## 3.55.3

- Window recordings now show shortcuts such as Ctrl+B and Command+L in larger text on a darker background for two seconds. Long shortcuts scale down to fit narrow windows.

## 3.55.2

- Window recordings now show terminal shortcuts such as Ctrl+B even when you release the keys between frames.

## 3.55.1

- **The app ends an unresponsive hylad on Windows again.** A lock Windows takes of a file's bytes holds for every other process, where Unix's is advisory, and hylad took its lock of the bytes its pid is written in. So while hylad ran, another process reading that pid failed with "another process has locked a portion of the file", and the stop of an unresponsive hylad 3.55.0 added could not tell which process it was (issue #30). The lock is kept past the pid now, so the pid reads while the lock is held, and it still turns away a hylad of an earlier version, which kept those bytes, as one starts beside it during an upgrade.

## 3.55.0

- **hylad keeps taking its socket's connections, and a stop ends every hylad that runs.** One that could not take a connection as it came (a queue with no room, a wait interrupted) stopped taking every one after it, and ran with its clients waiting out i/o timeouts that never ended, with nothing in `hylad.log` (issue #30). The error is logged and waited out now. `hyla daemon stop`, `restart` and the app's own asking again also end a hylad that does not answer on Windows, where `ps` is no process lister and its lock is what names it, and a service's restart kills one its manager's signal did not end.
- **A window recording keeps the machine's audio.** The MP4 gets the sound the Mac plays, web views and other apps included, as its first audio track, and the microphone, where macOS 15 and the user's permission allow it, as a second one. The screen recording permission the recording already asks for covers the system audio; a stream for it runs beside the window's own, so audio keeps being captured when a web view or another helper process plays it.
- **A recording shows the combinations you press.** While a window is being recorded, a shortcut pressed with Command, Control or Option draws in the middle of the window for about a second, spelt as the menus spell it (⇧⌘P), so whoever watches the video sees what was pressed. A key that types on its own shows nothing.
- **The server build's downloads are smaller**: every `hyla-server` archive a release publishes is under 20 MB. A Linux or Windows build is packed with UPX, which restores the executable into memory as it starts, so what runs is its own code at its own speed; a macOS build is made smaller where it is built, with inlining off, since macOS kills a packed Mach-O. A `.tar.gz` archive is written with `gzip -9`, and making one needs `upx` on `PATH`.

## 3.54.0

- **AI Workspace** (Cmd/Ctrl+Shift+I) suggests prompts for four workflows (Swarm, Wormhole, Universe and Dream). Skill setup preserves conflicting third-party skills, and the retired AI history and screen selection workflows are gone.
- **Checkpoints can cherry-pick, rebase, bisect, replay and blame**: `hyla checkpoint cherry-pick <id>` applies one turn's changes to a working tree, `rebase` replays a segment on a new base, `bisect` finds the first checkpoint where a check fails, `replay` retries a recorded instruction in a worktree with an agent pane, and `blame <file>[:line]` links a line to its checkpoint, instruction and session.
- **`hyla goal` starts and resumes Goal Workflow sessions**: `hyla goal install|status|setup|plan|execute|resume` finds the agent's goal skill, inspects the repository contract and checkpoints, and starts the agent session with the right `/goal` prompt.
- `hyla wormhole pack` and `open` transfer a Git checkout and optional task history through a private directory. (see [Wormhole](./docs/wormhole.md))
- **More ways to explore in Parallel Universe and Arena**: `hyla universe` shows live metrics (tests, memory, latency, changes), compares a request across lanes, and `hyla universe combine` starts an agent that synthesizes a version from the existing lanes; Arena previews live worktrees together and can mirror browser actions. (see [Parallel Universe](./docs/universe.md), [Arena](./docs/arena.md))
- **Parallel Universe previews start themselves and mirror more**: `hyla universe preview <id>` reads the dev command from each worktree when `--cmd` is omitted (`package.json` scripts with the lockfile's package manager, `deno.json` tasks, a `Makefile` dev/serve/start target, Django, Cargo, Go, or a lone `index.html`), and passes the reserved port in `PORT` and `HOST` (`--port` for Vite). "Mirror" now syncs eligible form fields by id, name or DOM path with focus, and the route each pane moves to, `pushState` included.
- **Dreams report in the morning, replay tasks and run in Factory worktrees**: Dream runs support one-time scheduling and per-task Claude budgets, `hyla dream report` summarizes what was found, fixed and failed, `hyla dream review` gives a per-task verdict and changed files, `hyla dream replay` retries a task in a fresh worktree with another agent, and the Session menu now includes Review Dreams and Swarm Board. A dream can cap memory and CPU with `hyla dream start --max-memory-mb N --max-cpu-percent N`. (see [Dream Mode](./docs/dream.md))
- **`hyla evolve` gains budgets, parallel agents, fuzz checks and a binary goal**: `--agents` asks several agents in parallel and keeps the best candidate, `--budget` caps estimated spend, `--fuzz` runs a fuzz target, and `--goal binary` measures the compiled test binary; it compares three samples of a benchmark and saves `best.patch` on an improvement.
- **A tighter sidebar**: session rows are shorter and sit slightly indented under their project header, so a long list fits more sessions on screen.
- Codex, Antigravity and OpenCode sessions fork and resume reliably from Hyla, including agents without hooks and OpenCode v2 sessions.

## 3.53.0

- **The Feishu bot comes back on its own, and answers the turn it is sent**: the bot's connection was over once it ended — the log shows a reconnection two hours and forty-three minutes after a disconnect — and a turn of Claude Code after the first asked for a session ID the CLI had already kept, which it refuses, so the turn said nothing. The connection now reconnects by itself, with a wait that grows from a minute to five, and Claude Code's turns after the first go on with `--resume`. A file or image message no longer sends its error to an invalid address; the cards the chat answers by their buttons are pruned, so a click on an old card answers nothing again; the "Open in Hyla" button works after a restart; and a machine OpenCode does not run on says so at once, instead of waiting five seconds each turn. (see [Feishu](./docs/feishu.md))
- **Deploying a BeaconTower relay now has a page of its own**: [Deploy a BeaconTower Relay Server](./docs/beacontower.md) takes the whole path — install the binary on a VPS, run it bare, with TLS, behind Caddy or Nginx, or as a systemd service, then enable the host and add the pair code. It sits in the docs' sidebar beside [Remote Machines](./docs/remote.md), in English, Chinese and Japanese.

## 3.52.0

- **Pigo joins the built-in agents**: Hyla now knows [Pigo](https://github.com/smallnest/pigo) beside Claude Code, Codex, OpenCode, Antigravity and Pi. `hyla skill setup` installs its skill and `SessionStart`, `PreToolUse` and `Stop` hooks into `~/.pigo/config.json` (following `PIGO_HOME`); the sidebar wears Pigo's mark, the screen rules tell working from idle, and a pane's session, timeline, chat and sessions pane read Pigo's own records under `~/.pigo/sessions`. Subagents shows the `task` calls Pigo published to `$PIGO_HOME/subagents`, with what a running one does now; fork and resume use `pigo --resume <id>` (`--fork-session` for a fork); Handoff, Arena and Cross-Review offer it; and Feishu chats run turns with `pigo --output-format stream-json`, whose events name the session and carry the answer, the model and the tokens.
- **`hyla update` checks from the command line**: the CLI asks this machine's running app to run its updater check now — the app's update window shows as a menu check does, and the CLI reports the version found, one downloaded and staged, up to date, or an error. The server build shares `hyla daemon update`'s in-place update; a named version is still the user's to go back to.

- **Profiles save and switch a machine's Hyla state**: **Settings › Profiles** — also **Hyla › Save Profile…** / **Load Profile…**, and `hyla profile list|save|load|import|export|rename|delete|previous` — saves the current settings, preferences, projects, sessions and pane layouts, agent conversation IDs, plugin enable state, configuration and secrets, and the Feishu app secret as a plain JSON profile (mode 0600). Scrollback, ended conversations, plugin binaries and plugin data are not included. Loading shows a summary and security warnings, ends current programs, restores the profile's sessions and layout (resuming agent conversations, not rerunning plain shell commands), rebuilds local terminals, web views and plugin views, and keeps the state before it as one **Restore Previous State** point; a failed load rolls back. Profiles can also be exported to and imported from any local file, and the CLI needs a running Hyla.

## 3.50.0

- **A sessions pane switches a coding agent to another of its sessions**: **Pane › Open Session List** (`Cmd+Alt+O` on macOS, `Ctrl+Alt+O` elsewhere) splits a pane beside the coding agent running Claude Code, Codex, OpenCode or Antigravity (`agy`). It lists the agent's own sessions, with those updated in the last 24 hours under **Recent** and the rest under **Older**; clicking a group's heading folds or opens it. Clicking a session switches the agent in that pane to it, restarting its shell with the agent's resume command in the session's directory. The pane comes back with Hyla after a restart.
- **Restart Service brings a background service onto this version**: when `hylad` runs as an installed service that still names an older executable, restarting it from Hyla now points the service at the app's executable, and a `daemon serve` hylad is recognized while stopping it, so the Restart Service chip no longer stays after a restart.
- **`hyla daemon goroutines` inspects a stuck hylad**: hylad answers a client's welcome and dumps its goroutines without taking its daemon lock, so a stuck hylad still says which one answered; `hyla daemon status` times out with a hint to run it (hosts get this with their next update).

## 3.49.0

- **First-party plugins come from their own repository**: the bundled plugins (web games, camera, pomodoro, music, timeline, k8s and others) are now published and updated from `smallnest/hyla-plugins`. The plugin market points at it, so the plugins you have keep updating; the release no longer builds them itself.
- **The hyla command installs where you can write**: on macOS, setup uses the existing link or the first writable directory (Homebrew's bin on Apple Silicon) and asks for an administrator's password only when none is writable.

## 3.48.0

- **Remote Desktop can be refused**: **Settings › Remote Connection › BeaconTower** has an **Allow Remote Desktop** switch, on by default, and `remote-desktop = false` in the configuration turns it off. A host with it off closes remote desktop streams at once, and Hyla Pocket neither offers the desktop nor opens `/pocket/desktop` (hosts get this with their next update).
- **The remote desktop's toolbar folds and moves**: its arrow folds it to its status dot and the machine's name, and the arrow or a double-click on the toolbar unfolds it. Drag the toolbar to move it, kept inside the view, off what is behind it.
- **The hyla skill teaches a swarm**: when a task splits into parts that subagents can do at once, the skill gives each subagent a pane of its own — one pane per subagent, each running its own agent — briefed with `hyla send`, waited for with `hyla wait`, read with `hyla read`, and closed when done, with `hyla context` and `hyla claim` keeping them aligned.

## 3.47.0

- **Remote Desktop on a BeaconTower host**: a connected host shows **Remote Desktop** in its sidebar menu and on its Settings page. It opens a live view of the host's screen in a browser pane, and this computer's mouse, keyboard and clipboard drive it; a text copied on the host reaches this computer's clipboard. **Fit** and **Full** size the screen, **Paste** sends this computer's clipboard to the host, and a menu picks the display when the host has more than one. The picture is H.264 through the encrypted BeaconTower tunnel, with JPEG where the browser cannot decode it. The host must be a Mac and must grant Hyla **Screen Recording**; without **Accessibility** the view is read only. Hyla Pocket shows the same view at `/pocket/desktop` (hosts get this with their next update).
- **The Markdown preview renders HTML**: the preview of a Markdown file shows its HTML, images beside it included, in a web view, and images that point at a local file show too.

## 3.46.0

- **A Markdown file opens in a Markdown editor**: a file pane that shows a `.md` file gets a toolbar, a rendered preview beside the text, a foldable outline of its headings, find, a link bar and a table tool. **Source**, **Split** and **Preview** in its status bar choose what the pane shows, with the character and word counts beside them, and **Focus Mode** hides all but the text. A file that starts with YAML frontmatter opens in **Source**, so the frontmatter stays as it is. **Command-S** saves as a file pane's does. The Files panel's open button names a Markdown file **Open in Markdown Editor**. Shortcuts: **Command-/** switches Source, **Command-F** finds, **Shift-Command-F** toggles Focus Mode, **Shift-Command-O** toggles the outline, **Command-K** makes a link, **Command-I** italics, **Command-B** bold.

## 3.45.0

- **A file pane is an editor**: **Open in a File Pane** in the Files panel opens the file in a pane you can type into. Typing takes the keys at once; the pane's title wears a dot and its header shows a **Save** button while the text is unsaved. The button, **Command-S** on macOS and **Control-S** elsewhere, writes the text back to the file on the pane's host, local or remote, and a save the host refuses says why in a toast. The Files panel's own viewer stays a viewer. Text you changed stays as you left it until you save, and the close button left the Files panel's header, as the viewer's header keeps its own.

## 3.44.0

- **A Feishu chat survives the Mac sleeping**: the bot's tenant token now expires by the wall clock instead of the SDK's monotonic one, which stops while the machine sleeps and left every card, reply and read refused after a long sleep; when Feishu refuses a token, the bot drops it and takes a new one (hosts get this with their next update).
- **The podcast plugin's curated Chinese shows subscribe again**: the list now points at the shows' channel pages and at 硅谷101's Fireside feed, all 274 episodes of it, instead of addresses the feeds no longer answer; a channel page counts its episodes, and a card made from one reads "15 of 274 eps" and falls back to the page when its feed stops answering.

## 3.43.0

- **`hyla doctor` says what is wrong with this machine's Hyla**: one line for the build and the directories it uses, the configuration and any key the file gets wrong, whether hylad runs and whether it still runs the code of the Hyla installed, its service, the plugins that failed to load, the skill the coding agents read, and where the `hyla` command is. Each line that can be fixed names what fixes it, and the command exits `1` when one check failed, so a script can tell. `--json` prints the same for a script.

## 3.42.2

- **A project can be hidden from the sidebar**: **Hide Project** in a project's context menu takes it and its sessions out of the sidebar, and **Hidden Projects**, folded at the sidebar's bottom until a click on its heading, lists it; **Show Project** in its rows' context menu brings it back, and a click alone leaves it hidden. Its sessions keep running and stay in the command palette. The SSH and K8s projects cannot be hidden.
- **A plugin hears its events in order**: the SDK runs a plugin's notifications one after the other as they come, so a pane's working status is not overtaken by the idle one after it, which left the Hongguo plugin's auto-pause missing an agent that finished (hosts get this with their next update).

## 3.42.0

- **`hyla events` tells of an agent's turns**: it reports `turn.started` as an agent goes to working and `turn.ended` as it stops, each with the pane and the agent.
- **A pane ends when its agent exits**: **Settings › General** has **Close the pane when an agent exits**, off until you turn it on. With it on, the pane an agent ran in ends as a shell's does when the agent goes: it prints `[Process exited …]`, hangs up the shell, and a fresh one starts with `[Restarted]`, with the screen kept in the scrollback. The programs the shell started, as a dev server, end with it (hosts get this with their next update).
- **Feishu chats have their own project**: the sessions a chat starts with `/new` go into a project of their own, which the sidebar names in your language (Feishu, 飞书会话, Feishu セッション); a `/new` that names another project still goes there. The first time Hyla starts after this update, the sessions the chats were already bound to move into it; a session you move elsewhere afterwards stays where you put it (hosts get this with their next update).
- **Four more Red Alert 2 sounds are built in**: the sound list now offers **battle-control-online**, **battle-control-terminated**, **unit-lost** and **unit-ready**, beside the three it had.

## 3.41.0

- **A session rings when it ends**: a session that runs an agent chimes as it ends, so that a long run's finish reaches you as its turn's does. **Settings › Notifications** keeps one switch to a state, and a state's chime rings with its notification; a session's end has no notification, so it has its own switch. **Test** is gone: choosing a sound rings it, and **None** is first in the list. A configuration that keeps `chime-waiting`, `chime-done`, `chime-failed`, `notify-sound` or `notify-chime` is read on.
- **Settings › Appearance: the interface has its own text size**: `app-font-size`, 10 to 20 points and 13 as designed, sets the size of Hyla's window, its dialogs and the pages it draws for plugins, with the buttons, fields and menus around them growing to hold it. The terminals keep `font-size` under **Settings › Terminal**, so a bigger terminal's text is no longer a bigger window, and **View › Bigger** grows them alone. `app-font-family` and `app-font-fallback` name the interface's font beside it.

## 3.40.0

- **A chime for each state an agent reaches**: **Settings › Notifications** gives a chime to a session that waits for you, one that finishes its turn, and one that fails, each with its own sound and its own switch, on one line with a **Test** button that plays it. Hyla's chime rings when an agent finishes, as before; the other two are off until you turn them on. The old **Play a sound** switch and the **Send test notification** button are gone, and so is the sound setting they left behind.
- **Red Alert 2's sounds are built in**: the sound list now offers **mission-complete** ("mission accomplished", for a finished turn), **kirov-reporting** ("Kirov reporting", for a session that waits for you) and **nuclear-warning** (EVA's warning, for one that failed), beside Hyla's own chime, the system's sounds and your own files. They come from the Red Alert 2 Claude Sounds project, MIT licensed.
- **Settings › Appearance**: the Plain background is gone; Petal, Inkstone and Dock remain.

## 3.39.0

- **The menu bar's actions carry icons**: Hyla, Session, Edit, Pane, View and Plugins show the app's own glyphs beside their actions — settings, a new session, an open project, the arena, the panes' splits and zoom, the views' toggles, the text's size (a letter A with a plus or a minus), undo, redo, cut, copy, paste, manage plugins, and record, which turns into the square of a stop while it records. An action without one keeps the icon's column, so the labels of a menu line up, and the Window menu's Minimize, Zoom and Bring All to Front hold it too.
- **The quick terminal's zoom button grows it to Hyla's window**: pressed, the panel lies over the window, as big as it is and in the same place; pressed again, it comes back to the frame it came with, which is the one it comes with the next time.
- **View › Open Command Palette**: the palette the Session menu's Go to Session opens, under the name the docs give it, with its shortcut. **View › Toggle Sidebar** is **Toggle Left Sidebar** now, and the side panel's toggle left the menu: its shortcut and the palette keep it.

## 3.38.0

- **The quick terminal is a floating window**: its shortcut (Ctrl + `) shows it centered on the screen with the pointer, rounded and resizable, at the size you last gave it, over every app, full-screen ones included. It shows a session's panes as the window does, their headers saying the shell, its directory, and the ways to **split**, **zoom** and **close** a pane: buttons, because a floating panel never makes the app active, and the menu's shortcuts do not reach it. It stays as you go elsewhere; the shortcut shows and hides it, and closing its last pane only hides it. Its session is the panel's alone, out of the sidebar and the palette.
- **Settings' secrets are password fields**: the Remote Connection relay token, Feishu's App Secret, the plugins' secret settings, and the Sync page's WebDAV password, S3 keys, GitHub token and passphrase show as dots, with an eye that shows what they hold while the field has the focus, and hides it again as the focus leaves. A Feishu secret the machine keeps shows as dots, and **Check and Connect** uses it while it is the same app.
- **A crash says what it was**: the app's standard error, a panic's trace among it, goes to `hyla-app.log`, with a line at each start.
- **Settings › Notifications**: the Dock badge and bounce switches are gone, which showed nothing.
- **Sidebar**: a folded project sits nearer the one above it, and the palette's session rows leave no dangling separator.
- **Panes**: an exited pane says it once, over its screen, rather than in its header too.

## 3.37.6

- **Chime when an agent finishes**: Hyla rings when a session's agent finishes its turn, as Rex does, whether or not you are looking at it. Pick the sound in **Settings › Notifications › Sound**: Hyla's own, one of the system's (Ping, Glass, Tink and the others) or a file you put in `~/Library/Application Support/hyla/sounds`; **Test** plays it, and **Chime when an agent finishes** turns it off.
- **A terminal's mark in the sidebar**: a session that runs a shell, rather than an agent, now shows the terminal's mark, or the logo of the program it runs, before its name, instead of leaving the space empty.
- **Settings**: **Remote Connection** is no longer tagged experimental.

## 3.37.5

- **Music pane (`hyla.music` v1.0.3) synced lyrics from the web**: the Music pane now finds synced LRC lyrics on LRCLIB, with NetEase as the fallback, and saves them beside local tracks. Turn it on or off with **Auto-download missing lyrics** in the plugin's settings (on by default). Your own lyrics edit always wins over a downloaded one, and you can replace a downloaded lyric or clear your edit.
- **Settings › Hosts › `tcp://` listener**: a listener now times out a client that stops responding (40 seconds to send a request header, 2 minutes to write a response, 1 MiB headers), and takes at most 256 connections at once. A flood of connections no longer holds the daemon's memory.
- **Feishu**: a sender who is not on `feishu-allow` can no longer take a message or a window's event before being refused, and Hyla tells them to add their open_id to the list. A message whose text arrives as a plain JSON string now shows as its text.
- **Pane status**: a program that takes an agent's place in a pane ends the agent's working or waiting status, and a status the agent declares stands while its program changes the screen.
- **Agent detection**: detection rules load in a stable order, and a prompt after the current one no longer counts as the area after the current prompt.
- **Hooks**: installing an agent hook keeps the hook settings file's other keys as they are.

## 3.37.4

- **Window recording control bar workflow & menu placement (`Plugins › Record Window`)**:
  - Clicking **Record Window** (`Cmd+Alt+R`) now opens the capture-excluded floating control bar first without immediately starting capture; recording begins when you click **Start Recording** on the bar (with a `×` button to dismiss before recording) and ends when you click **Stop**.
  - Moved **Record Window** to the bottom of the **Plugins** menu beneath a separator (and grouped its shortcut under **Plugins** in **Settings › Keyboard**).

## 3.37.3

- **macOS window recording stability & clean capture (`View › Record Window`)**:
  - Fixed an immediate crash when starting or stopping window recording caused by Objective-C autorelease pools being popped on a different OS thread after awaiting ScreenCaptureKit callbacks.
  - Moved the recording timer/Stop pill out of the main window into a standalone capture-excluded floating panel (`NSWindowSharingNone`), so the recording controls remain visible on screen without appearing in the recorded MP4 video.
- **Magpie moved to the plugin catalog (`hyla.magpie`)**: moved the built-in Magpie pane to an optional external first-party plugin installable from the plugin catalog while keeping existing upgrades smooth.

## 3.37.2

- **Music pane (`hyla.music` v1.0.2) playback fixes**: playback now defaults to **Repeat All**, so a queue keeps playing after the last track instead of stopping. The repeat button shows a different icon for each mode (repeat all, repeat one, and "play through once" without repeat), and the transport and playlist buttons no longer wrap their labels onto two lines in a narrow pane.

## 3.37.1

- **Music pane (`hyla.music` v1.0.1) Now Playing polish**:
  - Hides the **Synced Lyrics** panel when the current track has no lyrics (keeping **Edit LRC** accessible beneath the track details) and centers the Now Playing cover art, song title, and metadata.
  - Reads embedded cover artwork from local and streamed audio files when playing, and displays a spinning vinyl record (paused when playback pauses) whenever a track has no cover image.

## 3.37.0

- **Terminal image viewer (`hyla view`)**: display PNG, JPEG (with automatic EXIF orientation), GIF, WebP, BMP, and TIFF images directly in the terminal via the Kitty Graphics Protocol (`hyla view photo.jpg` or piped stdin), automatically downscaling large images to fit the terminal viewport with optional `-w`/`--width`, `--height`, `-s`/`--size <WxH>`, and `--original` flags.

## 3.36.0

- **App UI font & multi-fallback settings (`Settings › Appearance`)**: choose a custom interface font (`app-font-family`) and ordered fallback font stack (`app-font-fallback`) for Hyla’s chrome and embedded plugin WebViews (`--hyla-font-ui`), with installed UI and CJK families searchable directly from Settings.
- **Sidebar selected-row polish**: added subtle embossed top/bottom inner highlights and softer layered drop shadows (with `10px` corner radius) to selected sidebar rows in both light and dark modes.

## 3.35.0

- **Music player plugin (`hyla.music` v1.0.0)**: native background audio playback via `mygo/audio` (MP3, FLAC, Ogg Vorbis, AAC/M4A, WAV, and remote HTTP audio URLs) with synced LRC lyrics (bilingual lines, click-to-seek, inline LRC editor), Albums grid, Favorites and custom Playlists (plus M3U import), local folder scanning, `Cmd/Ctrl+Alt+U` shortcut, and optional auto-pause when a coding agent finishes.
- **Persistent `sidebar.footer` plugin slot**: declarative plugins can now mount compact status/control cards docked at the bottom of the left sidebar (and automatically floating at the bottom-left when the sidebar is collapsed, hiding cleanly at `0px` when idle), used by `hyla.music` so playback continues with live lyric & transport controls after closing the Music pane.

## 3.34.0

- **Native macOS window recording (`View › Record Window`, `Cmd+Alt+R`)**: single-window capture via ScreenCaptureKit + AVAssetWriter (`purego`, zero CGO) recording terminals, sidebar, and embedded WebView panes (such as the Camera pane) with microphone audio, bottom-right live timer/Stop HUD, clean shutdown finalization, and MP4 output to **Downloads**.
- **Camera pane (`hyla.camera` v1.0.2) & `open_pane` polish**: `target = "open_pane"` plugin actions now set the pane title from the localized slot title (`Camera` / `摄像头` / `カメラ`) rather than the menu action verb phrase, and the Camera pane probes real hardware camera and microphone names on initialization instead of showing generic `Camera 1` / `Microphone 1` labels.

## 3.33.1

- **Camera pane (`hyla.camera` v1.0.1) & `media.capture` improvements**:
  - Tightened `blob:` download origin checks for `media.capture` plugins, added `download.done` confirmation so large recordings are never revoked before finishing, and disabled WebView background throttling while `media.capture` is granted.
  - Upgraded the Camera pane with non-disruptive microphone muting, microphone selector + live audio level meter, pause/resume recording with elapsed timer, device hot-plugging & disconnect recovery, Fill/Fit aspect toggle, 1080p ideal resolution with fallback, live theme/locale reload, saved preferences, and WKWebView Picture-in-Picture fallback.

## 3.33.0

- **Camera plugin (`hyla.camera`) & `media.capture` permission**: new declarative Camera pane (**Pane › Open Camera Pane**, `Cmd+Alt+C` on macOS / `Ctrl+Alt+C` elsewhere) with live webcam preview, microphone toggle, and recording saved directly to **Downloads** — built for recording tutorials alongside terminals. Plugins can now request the `media.capture` permission for WebView camera/microphone capture.

## 3.32.0

- **beeGames Games pane (`hyla.webgames` v2.0.0)**: rebuilt the Web Games pane with live Bee.games catalog browsing, instant search, 11 category filters, favorites, recent history, random pick, offline fallback snapshot, and in-pane HTML5 gameplay with coding-agent auto-pause. Plugin webview slots with `network` permission can now opt into `allow_frames = true` for `https:` iframes and user-initiated external links.
- **Fix Install Skill for Agents menu action**: **Plugins › Install Skill for Agents…** and its command palette entry now open **Settings › Agents** (and are available even when no terminal pane is focused).

## 3.31.1

- **Install Skill for Agents moved to the Plugins menu**: moved **Install Skill for Agents…** from the **Pane** menu to the **Plugins** menu, and grouped it under **Plugins** in **Settings › Keyboard**.
- **Smoother streaming in Chat view**: stopped restarting the scroll glide animation on every streamed word when already at the bottom of a conversation, eliminating redundant full-window repaints during streaming replies.
- **Cleaner Info side panel**: removed the **Shared Context** card from the **Info** side panel; the underlying shared context board used by `hyla context`, handoff briefs, and agent hooks remains unchanged.

## 3.31.0

- **Fork works for every agent Hyla knows, and says why not when it can't**: **Pane › Fork Agent Session** (`Cmd+Shift+F` on macOS, `Ctrl+Shift+F` elsewhere) now forks OpenCode through its server API (`session.fork`) with a fallback for OpenCode 1.x, and branches `agy` sessions with `/fork`; Gemini and Qwen sessions, which run as `agy`, fork too. Plugin agents can declare `fork_argv` in their `[[agents]]` manifest entry, so third-party agents fork without a Hyla change.
- **Hyla installs agent hooks itself**: hylad installs an agent's hook the first time it sees that agent start without one, so a pane that would otherwise be refused as "no forkable agent session" is fixed on the next start. This is what OpenCode and Pi panes were missing.
- **Install Skill for Agents**: new **Pane › Install Skill for Agents** and a matching palette action install the skill and hooks for every installed agent, and **Settings › Agents** has an **Install for All Agents** / **Update All Agents** row that does the same with one click.

## 3.30.1

- **Handoff in Session and pane context menus**: **Handoff to Another Agent…** is now available from the top-level **Session** menu and from any terminal pane header's right-click context menu (switching focus to the clicked pane), in addition to the **Pane** menu and the **Info** side panel.
- **Cleaner Session menu layout**: moved **Open Project…** to the top of the **Session** menu and added a separator above **Multi-Agent Arena…** to group session creation separately from multi-agent workflows.
- **Cross-pane collaboration docs & website showcase**: added English, Chinese, and Japanese documentation plus an interactive 5-mode cross-pane collaboration guide on the website.

## 3.30.0

- **Cross-Pane Agent Handoff (`hyla handoff`)**: **Pane › Handoff to Another Agent…** (`Cmd+Shift+X` on macOS, `Ctrl+Alt+X` elsewhere) and `hyla handoff` extract recent timeline turns, git status, and shared notes from the current pane into a structured markdown brief and hand it to a new split with another coding agent (Claude Code, Codex, `agy`, OpenCode, Pi) or an existing sibling pane without losing text to large terminal pastes.
- **Session Shared Context Board (`hyla context`)**: share decisions, API contracts, and file references across panes in the same session from the **Shared Context** card in the **Info** side panel or via `hyla context set|note|ls|rm|clear|auto`. Newly started agents receive the board on `SessionStart`, and running Claude Code panes receive only incremental updates on `UserPromptSubmit` via `hyla skill setup` (zero extra tokens when unchanged), with optional **Auto-sync** turn summaries. Hosts get these RPCs with their next update.

## 3.29.0

- **Hongguo Short Drama plugin (`hyla.hongguo`)**: Hongguo short drama has moved out of the core app into an independent first-party WebView plugin installable and updatable from **Settings › Plugins** (Plugin Market), so upstream Hongguo playback or signature fixes can ship via plugin updates without waiting for a full Hyla release. Existing watch history, device profile, and preferences migrate automatically on first launch, saved Hongguo panes open seamlessly via the plugin, and playback supports Picture-in-Picture and automatic pause when a coding agent finishes its turn.

## 3.28.4

- **Fix Hongguo short drama playback**: updated the Hongguo client (`openhongguo`) so resolving and playing episodes works again after Hongguo's server-side playback signature change.

## 3.28.3

- **Feishu follows updated default agent and resets bindings on `/new` and `/close`**: changing the default agent in **Settings › Feishu** (`feishu-agent`) now takes effect on existing chats in background command mode instead of staying stuck on a previously bound agent, starting a fresh session and conversation for the new agent while still preserving explicit `/new <project> <agent>` overrides. Running `/new` or `/close` also resets stale agent and conversation bindings cleanly.

## 3.28.2

- **Restart `hylad` from the menu bar / tray menu**: the menu bar icon (macOS) and tray icon (Windows and Linux) now include a **Restart hylad Service** item so you can restart the background service directly from the icon menu.

## 3.28.1

- **Fix reconnect after restarting the background service**: clicking **Restart Service** after installing a new version no longer leaves the app stuck connecting while the new `hylad` is already running in the background. Restarting now detaches the old connection cleanly, prevents an in-flight dial from being discarded by a late disconnect callback, sends `SIGTERM` so older daemons save their sessions gracefully (with `hylad` handling both `SIGTERM` and `SIGINT`), and waits for the old daemon to exit before reconnecting.
- **Inkstone background & streamlined background choices**: **Settings › Appearance** adds **Inkstone** (`background = inkstone`, 草墨石砚), a celadon inkstone wash paired with matching warm paper cards, sidebar hover/selection tints, hairlines, and default terminal background in both light and dark modes. The built-in background list is streamlined to **Petal**, **Inkstone**, **Dock**, and **Plain**; existing configs naming retired washes migrate automatically without errors (`meadow` to `inkstone`, others to `petal`).

## 3.28.0

- **Deny-to-Teach**: **Deny & Teach** in the **Changes** panel (`hyla rule add`) reverts a hunk and saves a permanent rule to `AGENTS.md` or `.hyla/rules.md`.
- **Cross-Agent Path Claims & Clash Radar**: `hyla claim` reserves files or globs in `warn` or `block` mode (integrated into `PreToolUse` agent hooks), and `hyla clash check` runs disposable trial merges with optional test commands across parallel branches.
- **Overnight Autonomous Factory & Runaway Circuit-Breaker**: `hyla factory` runs queued GitHub issues or prompts across isolated worktrees with wall-clock, output-size, and repeated-error circuit-breakers, auto-enqueues verified branches into the Merge Queue, and sends morning digest cards to Feishu.
- **Web Games Plugin (`hyla.webgames`)**: first-party WebView plugin in the plugin market with 5 built-in games (2048, Snake, Tetris, Breakout, Minesweeper), custom URL bookmarks, high scores, and automatic pause when a coding agent finishes its turn.

## 3.27.0

- **Multi-Agent Arena**: **Session › Multi-Agent Arena…** (`Cmd+Shift+A` on
  macOS, `Ctrl+Alt+A` elsewhere) and `hyla arena` race Claude Code, Codex,
  OpenCode, Pi, and Antigravity (`agy`) side by side in isolated git worktrees
  on the same prompt, run tests across every contestant concurrently, jump
  straight to any contestant pane, and merge the winner cleanly.
- **Adversarial Cross-Review**: **Pane › Cross-Review with Another Agent**
  (`Cmd+Shift+V` on macOS, `Ctrl+Alt+R` elsewhere) and `hyla review` open a
  read-only review split using another installed agent to audit uncommitted,
  turn, or branch changes.
- **Zero-LLM Browser Verification Recording & Replay**: record and replay
  deterministic browser verification flows directly from the browser pane
  toolbar (**Record** / **Replay** buttons) or `hyla browser record|replay`
  with pixel-diff PNG baseline comparison.
- **Local Merge Queue, Anti-Cheat Guard & Feishu Approval**: **Session › Merge
  Queue…** (`Cmd+Shift+M` on macOS, `Ctrl+Alt+M` elsewhere) and `hyla mq` land
  agent branches in verified trains, isolate failures and bounce errors back to
  originating agent panes, flag deleted tests / skips / CI tampering before
  merging, and send screenshot approval cards to Feishu.

## 3.26.2

- **Fork Antigravity CLI (`agy`) sessions**: **Pane › Fork Agent Session**
  now detects active `agy` conversations automatically, opens a split pane
  resuming the conversation, and runs `/fork` once the prompt is ready.
- **Fork shortcut, OpenCode 1.x fallback, and clearer feedback**: the
  macOS default shortcut for **Pane › Fork Agent Session** moved from
  `Cmd+Option+D` (which macOS reserves for hiding the Dock) to
  `Cmd+Shift+F`; OpenCode 1.x CLIs without the `api` subcommand now fall
  back cleanly to `opencode --session <id> --fork`; and invoking fork on a
  pane without a forkable agent session now shows a toast saying why.

## 3.26.1

- **The daemon that runs keeps its socket**: a hylad started from a Hyla
  pane, a script or a test — with another home's lock but the running
  daemon's `HYLA_SOCKET` — used to unlink the socket the running hylad
  listens on, and then take it away as it ended, leaving the daemon alive
  but unreachable: every new pane said *hylad is not running: … no such
  file or directory* until Hyla was restarted. A hylad that finds another
  answering on its socket now says so and leaves it alone, and the CLI's
  own test takes a socket of its own.

## 3.26.0

- **Fork an agent's session into a pane of its own**: **Pane › Fork Agent
  Session** (`CmdOrCtrl+Alt+D`) opens a copy of the conversation the focused
  pane's agent runs — `claude --fork-session`, `codex fork`, `pi --fork`,
  and OpenCode's own `session.fork` — as a new split pane, so a second line
  of work starts from the same history instead of from nothing. A CLI too
  old for OpenCode's `session.fork` forks with `--fork` instead. The action
  stays disabled in a pane that runs no agent session, and a fork that fails
  says why in a toast.

## 3.25.1

- **Conversations of OpenCode 2.4 show their answers again**: OpenCode 2.4
  moved an assistant message's parts into a table of its own,
  `session_part`, and left the message's data with none, so a conversation
  Hyla read showed the prompts alone: no answer, no reasoning and no tool
  of any turn written since. The chat view, the timeline pane and a
  subagent's view read them from that table again, and a tool's output is
  read where OpenCode keeps it now, in its content.

## 3.25.0

- **Resume programs when sessions start again**: a program that reports
  its own resume command (OSC 7577, as Neovim and lazygit can) now runs
  that command again instead of a bare shell when Hyla restores the
  session after a restart. Turn it on in **Settings › General › Resume
  programs**; it is off by default. **Resume these programs only** limits
  it to the program names or absolute paths you list, and leaving it
  empty resumes any program. Only a program that holds the terminal's own
  token can report, and a reported command never runs as root. Hosts get
  this with their next update.

## 3.24.1

- **Pomodoro improvements (`hyla.pomodoro` 1.0.1)**: double-click the dial
  time to set a custom focus or break duration before starting; the new
  setting is saved with the timer. Added a **White Noise** ambient
  soundscape and raised the default ambient volume. Ambient sound now
  previews live while you change it in **Settings**, and the chimes and
  ticks play reliably again on macOS.

## 3.24.0

- **Pomodoro focus pane (`hyla.pomodoro` 1.0.0)**: new external Pomodoro
  focus studio pane available in **Settings › Plugins** (installable from
  the Plugin Marketplace), featuring a radial watch dial that adapts to
  Light/Dark themes and focus/break phases, task queue with estimated
  pomodoros and finish-time calculation, 7-day focus report and streak
  tracking, locally synthesized Web Audio completion chimes and ambient
  focus soundscapes, desktop notifications, and full English/简体中文/日本語
  localization (**Pane › Open Pomodoro Pane**, `CmdOrCtrl+Alt+O`).
- **Indigo background wash**: added the royal-blue Indigo wash in
  **Settings › Appearance** (and `background = indigo` in the configuration
  file), with tailored light and dark palettes and localized names.

## 3.23.2

- **Remote host status and Connect/Disconnect controls**: **Settings › Remote
  Connection** (BeaconTower, Tailcat, and P2P) and the sidebar host headers
  now display live connection status (`Connected`, `Connecting…`, `Failed`,
  `Version mismatch`, and `Disconnected`) along with connection error
  details. You can explicitly **Connect** or **Disconnect** any remote host
  from Settings, the sidebar hover button, or the sidebar right-click menu;
  manually disconnected hosts stay disconnected across restarts until you
  connect them again.

## 3.23.1

- **HylaPocket pairing over BeaconTower**: **Settings › Remote Connection ›
  BeaconTower** now encodes `hyla://pair?code=bt1_…&name=…` in its QR code so
  HylaPocket fills in the host name automatically when scanned, and
  `hyla pocket beacon [--qr]`, `hyla pocket code`, and `hyla pocket qr` print
  the BeaconTower pairing code (listing both codes when Tailcat and
  BeaconTower listen together).
- **BeaconTower reliability & settings fixes**: fixed WebSocket relay
  transport for large encrypted frames (disabling permessage-deflate on
  already-encrypted AEAD traffic, raising the read limit to 128 KiB, and
  omitting default `:443`/`:80` ports in `WSURL`), hardened the stream
  multiplexer and relay server, saved relay/token changes on blur as well as
  Enter in **Settings › Remote Connection › BeaconTower**, and accepted
  `hyla://pair?code=bt1_…` wherever a BeaconTower code is pasted. Hosts get
  the daemon and relay fixes with their next update.
- **Prebuilt `beacontower` relay binaries & installer**: releases now attach
  standalone `beacontower` binaries for macOS, Linux, and Windows (`amd64`
  and `arm64`) alongside a one-line VPS install script
  (`scripts/install-beacontower.sh`).

## 3.23.0

- **BeaconTower remote connections**: a fast, self-hosted zero-trust
  end-to-end encrypted relay alternative to Tailcat. Configure your
  relay server (`host:port`, `tls://`, `ws://`, or `wss://`) and optional
  access token in **Settings › Remote Connection › BeaconTower** (or via
  `hyla beacontower enable`), then paste the self-contained
  `beacontower://bt1_…` pair code (or scan its QR code) on another
  machine. Control traffic and every terminal pane share one X25519 + PSK
  + ChaCha20-Poly1305 encrypted multiplexed tunnel without repeating
  handshakes, and hosts get BeaconTower support with their next update.
- **Standalone `beacontower` relay server (`cmd/beacontower`)**: a
  lightweight single-binary encrypted relay you can deploy on any VPS,
  supporting native TCP/TLS and WebSocket (`/ws`) on one port,
  `/healthz` health checks, optional shared access token (`-token`), and
  zero visibility into decrypted terminal traffic.

## 3.22.0

- **IPTV pane (`hyla.iptv` 1.2.1)**: the PiP button shows the channel in
  a small window over other apps. Before this release, it did nothing on
  a Mac.
- **IPTV sources in `iptv.md`**: the presets of the IPTV pane are now the
  sources of `iptv.md` at the root of the repository, which the pane
  reads at start. Add a row to the table, and every pane shows the
  source. The preset for live TV in China is the best-fan/iptv-sources
  playlist, which lists the response time of each channel.
- **IPTV pane, a new source shows at once (`hyla.iptv` 1.1.1)**: a
  channel from a source that you add shows its programme at once, not
  after the next start.
- **Plugins can use picture in picture**: a plugin with network access
  asks the window with `webview.pictureInPicture` (permission
  `ui.webview`), and its pages may start picture in picture.

## 3.21.1

- **IPTV pane (`hyla.iptv` 1.1.0)**: the preset for live TV in China is
  now the Guovin/iptv-api playlist, which the project checks every day.
  The pane does not show the "last check" notice that this playlist puts
  first as a channel, and it reads a guide that is a `.gz` file.

## 3.21.0

- **IPTV pane with a program guide (`hyla.iptv`)**: a live TV pane in the
  style of Apple TV, with a guide that the playlist names: an "On Now"
  rail, the programme on every channel tile, a Guide tab with the day's
  line-up for each channel, and the current and next programme in the
  player. The plugin reads XMLTV guides (`x-tvg-url`) in UTF-8 or GBK,
  pairs them with the channels however the guide writes a number
  (`CCTV1`, `CCTV-1`, `CCTV1综合`, `CCTV5+`, `CCTV5PLUS`), keeps only
  the channels of the pane, and reads a guide again after six hours.

## 3.20.0

- The UI framework Hyla is built on, MyGo, is 0.10.0 now: a popup attached
  to a field is never taller than the window, so a long list scrolls inside
  it; a triple click selects a paragraph; layout takes about a twelfth less
  time; and a large Markdown document, as a chat's answer, reparses with a
  fraction of the allocations. Hyla reads its pages with newer x/net and
  x/exp, larksuite's SDK and modernc's libraries.

## 3.19.1

- Installing a plugin from the marketplace no longer gives up on a slow
  line: the download waits thirty minutes where it had a minute, and the
  catalog and a restart wait two and three. A plugin's process gets a
  minute to start and a minute to answer, where it had ten seconds each.
- Hyla's own downloads go through the proxy the system's network settings
  name, as a browser does — a marketplace, an update, a pet pack, a filter
  list. An install started from the window used to go direct, because a
  program the Finder started has no environment to read a proxy from. An
  `http-proxy` setting, in **Settings › Advanced** or the configuration
  file, forces one over the environment and the system. This machine's own
  services, and the networks it is on, are still reached directly.

## 3.19.0

- **Plugin Marketplace** in **Settings › Plugins**: browse curated plugins
  from Hyla's catalog (`plugin_market.json`, fetched live from GitHub with
  an offline built-in fallback), open project pages, review declared
  permissions in a confirmation dialog, and install or update plugins with
  SHA-256 verification and automatic hot reload.
- **Standalone Timeline WebView plugin (`hyla.timeline`)**: extracted the
  built-in timeline pane into a standalone sandboxed WebView plugin
  packaged for macOS, Linux and Windows on every release, with full
  localization (English, 简体中文 and 日本語), a cleaner header without a
  duplicate agent label, and automatic migration for saved timeline panes
  and **Pane › Open Timeline Pane** (`⌥⌘T` on macOS, `Ctrl+Alt+T` on
  Windows and Linux). External plugins now support localized manifests
  (`[i18n.<locale>]`), runtime locale updates and Windows `.exe` command
  resolution.
- **Antigravity CLI (`agy` / `antigravity`) timeline support**: Timeline,
  Chat and Subagents views now read Antigravity CLI conversations
  (`transcript.jsonl`, `conversation_summaries.db` and `history.jsonl`),
  including thinking spans, parallel tools, background tasks, subagents,
  errors and waiting questions (hosts get the daemon-side parser with
  their next update).

## 3.18.0

- **Pane › Open Hongguo Drama Pane** (`⌥⌘V` on macOS, `Ctrl+Alt+V` on
  Windows and Linux, or from the command palette) opens a built-in short
  drama pane powered by MyGo's native video player. Browse the full catalog
  with infinite scrolling across **All**, **Recommended**, **Live Action**,
  **Comic** and **Ranking**, search by title, resume from **History**, and
  let **Auto-Pause** pause playback whenever a coding agent finishes its
  turn (`ffmpeg` is used locally to decrypt protected episodes; hosts keep
  open Hongguo panes across restarts with their next update).
- Enabled plugins now start automatically when Hyla or `hylad` launches and
  as soon as they are enabled in **Settings › Plugins**, while disabled
  plugins stay `stopped` on startup and stop right away when disabled
  (hosts get the daemon-side behavior with their next update). While a
  plugin is disabled in **Settings › Plugins**, its **Restart** button stays
  visible but disabled, and stale runtime errors are cleared.
- In Simplified Chinese, the four pane entries in the **Pane** menu
  (**新建浏览器窗格**, **打开时间线窗格**, **打开子代理窗格**,
  **打开红果短剧窗格**) now use 窗格 consistently instead of 面板.

## 3.17.7

- A pane keeps its terminal when the agent in it quits: Ctrl+C twice in
  opencode, or `/exit` in Claude Code, left the pane showing the chat view,
  which only a session a chat drives — Feishu's, say — should show.

## 3.17.6

- The docs have a plugin tutorial: a pack of a theme, a wash and an agent,
  a card that runs in the daemon, and a sandboxed WebView pane, with the
  commands, settings, permissions, logs and packaging — in English,
  简体中文 and 日本語. The plugin reference now says what a pack's files
  hold (detection rules, washes, pets and their spritesheets, hooks and
  skills) and when a slot or an action is offered, and the home page links
  to the tutorial.

## 3.17.5

- A session a Feishu chat drives — one whose agent runs without a terminal
  — shows its conversation, where it showed an empty pane. A pane an agent
  runs in keeps its terminal, and **Toggle Chat** in the command palette
  (⌘P) takes it to the conversation, and back. No menu lists it and no
  shortcut has it.
- The Info view's folder card leaves opening the pane's folder to Zed: the
  button that ran `$VISUAL`, `$EDITOR` or vi in a split of its own is gone,
  and the card keeps **Open in Zed**, **Copy Path** and **Reveal in Finder**.
- A side panel narrower than the width its names need names the view it
  shows, as **Info**, and leaves the other views to their icons, whose
  titles tell, until the panel is wide enough for every name.

## 3.17.3

- The Magpie card says its rows, its title and **Refresh** in the language
  the app shows, where it said them in English in every language, and so
  does what the plugin says of itself in **Settings › Plugins**: its
  description, its action, and its **Gateway URL** setting. A language set
  to System follows the Mac's own, or the system's on Windows and Linux.

## 3.17.2

- Feishu chats whose directory comes from `feishu-dir` in **Settings › Feishu** expand a leading `~` to the account's home folder instead of failing the turn's `chdir` with a `fork/exec` error naming the agent binary, and report a missing directory as `no directory …` (hosts get this with their next update).
- Upgrading from 3.17.0 removes the migrated `hyla.feishu` App Secret from the system keychain so a secret changed later in **Settings › Feishu** stays across restarts, and an empty `allow` in the old plugin config leaves `feishu-allow` alone.
- `hyla plugin init --template pack` writes wash and agent-detection files in the format Hyla reads, and plugin hooks and skills update only the agents where Hyla's skill is installed without removing another agent's hooks.
- Syncing across machines carries removed plugins and plugin configs to the others, runs automatically when plugins or their settings change in **Settings › Plugins**, and keeps a plugin background wash when a sync arrives.
- **Settings › Plugins** shows large numbers without scientific notation, resets cleared number fields to their defaults, and keeps saved secrets when an empty secret field is saved; the Magpie card localizes its offline notice and waits a minute before retrying while Magpie is down.

## 3.17.1

- Feishu is a feature of Hyla's own, not a plugin: **Settings › Feishu**
  is where the bot is set up, **Settings › Plugins** does not list it, and
  `hyla plugin` does not print it. A bot that was set up from the plugin
  settings 3.17.0 added keeps them: its App ID and secret, who may use
  it, its agent and its directory move into the Feishu settings with the
  first start of this version, and the plugin's entry and files go, with
  a copy of what was read left in
  `plugin-config/hyla.feishu.json.migrated`.

## 3.17.0

- Hyla takes plugins. **Settings › Plugins** installs a `.hylapkg` package
  or links a plugin folder you are working on, and shows what each one may
  do, its settings and its log, with **Restart** and **Remove** beside
  them; **Plugins › Manage Plugins…** and the palette open it too.
  `hyla plugin` does the same from a terminal, with `init` to scaffold a
  plugin, `pack` to build a package, `dev` to link one and reload it as
  you edit, and `ls`, `enable`, `disable`, `rm`, `permissions` and `logs`
  besides.
- A plugin brings any of what Hyla has of its own: a coding agent to
  detect and to draw, with its timeline and its chat; a terminal theme, a
  background wash, a pet; hooks and skills for an agent; actions with
  shortcuts and menu and palette entries; a pane, a card in the side
  panel, a tab, or a page in Settings. Hyla draws what a plugin declares,
  in its own colors, or gives it a WebView of its own, kept apart from the
  rest of the app.
- A plugin that does real work runs as its own process: in hylad, where
  it serves every session and a headless server, or in the app, for what
  belongs to the window. Hyla starts it when it is wanted, keeps it
  alive, restarts it when it crashes and keeps its log. Feishu and Magpie
  are built-in plugins now, so a machine that watches a Feishu chat
  carries the bot as one.
- Plugins travel between your machines with your settings: the list of
  them and each one's settings arrive on the others, which mark what is
  not installed there yet. Secrets stay on the machine that holds them.
- There are SDKs to write a plugin with, `sdk/go/hylaplugin` for Go and
  `sdk/ts` for TypeScript, each with an example to start from, and
  `docs/plugins.md` is the reference.
- A plugin that runs in hylad needs this version's hylad on that machine
  too: a host whose Hyla is older says so, with the update a menu item
  away.
- The Chat view has a timeline down its left edge: a tick for each of
  your prompts, the turn in view in the accent, a click on a tick
  scrolling the conversation to that prompt, and resting on one showing
  what you asked and when.

## 3.16.1

- Hyla's macOS app is signed with a certificate of Hyla's own now, not
  ad hoc. macOS records the permissions you grant Hyla, such as Screen
  Recording and Accessibility, by that signature, and ad-hoc versions
  lost them with every update. Trust the certificate once, as an
  administrator, or macOS will not open this version:

  ```sh
  sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain <the release's Hyla.crt>
  ```

  The release's notes link the file. Then grant Hyla the permissions
  once more, in System Settings › Privacy & Security, and the versions
  after this keep them.

## 3.16.0

- The Chat view is any agent's conversation, from the records it keeps:
  what you asked to the right, what the agent wrote and reasoned on the
  column, its tools with how long each took, a run of tools folded to one
  row that counts them, and the step that runs now with its length and a
  Stop. The box at its foot sends a prompt, and names the model that
  answered. Pane › Toggle Chat, ⌥⌘C, gives a pane the chat in place of
  its terminal.
- A pane whose agent runs without a terminal, as a Feishu chat's does,
  shows its conversation as it opens, and a prompt sent from Hyla runs a
  turn of that chat: the agent runs in the session's background, as the
  chat's own messages do, and what it writes shows in the pane. A pane
  whose chat has not run a turn yet says so.
- The Chat view keeps its place as you move about, and no longer wears a
  button for its terminal: Pane › Toggle Chat turns it on and off.
- The side panel keeps no Subagents tab: the subagents have a pane of
  their own, Pane › Open Subagents Pane, ⌥⌘S, which shows what the tab
  did.
- A pane whose shell exits says so over the last of its screen, with the
  exit code and the ways out: start it again, or close it.
- A conversation reads again as the store's write-ahead log changes, so a
  turn just run, and a prompt just sent, show at once rather than at the
  next checkpoint of the store.

## 3.15.1

- The button that gives a pane's terminal over to a Feishu conversation
  shows only while a chat drives the pane, and on a pane whose chat shows:
  a turn that ended leaves nothing to show, and a page, a file, a timeline
  or the subagents have no terminal for the chat to take. Ordinary
  panes, which Feishu never drives, no longer offer it at all.

## 3.15.0

- The side panel has a Subagents view, ⌥⌘A or View › Show/Hide Subagents:
  the agents a session's coding agents gave their work to, a pane after a
  pane, each with what it was asked, how long it ran or has been running,
  and the step it runs now. A click goes to its pane. Claude Code tells
  Hyla when a subagent starts and ends, through the hooks an update adds
  by itself; a pane whose agent keeps no such record says so, and the
  agents' own records answer where no hook came.
- Pane › Open Subagents Pane, ⌥⌘S, splits the same list in a pane of the
  session's own, beside the agents: it splits, zooms, moves and closes
  like any other pane, and comes back with the session.
- The timeline's window is gone: the timeline is a pane, Pane › Open
  Timeline Pane, ⌥⌘T, and a second screen takes a pane as it took the
  window. `hyla do timeline.window` goes with it.
- The Info view keeps what the pane is (its directory, its processes and
  their ports) and the cards of Magpie and Feishu. The Timeline card goes,
  its turns being a pane's, and the Agents card with it: a logo an agent
  was given stays in the sidebar, and Hyla sets no new one for now.
- A pane whose stream hylad closed, as when another client took it, takes
  input again: the app drops the terminal at "[Disconnected]" and attaches
  anew. The scrollback the app kept for that pane is what it does not
  bring back.

## 3.14.0

- A session moves to another project of this machine: drag its row onto
  the project's name, and it goes last there, or onto a session's row,
  and it takes that row's place, above or below its middle. The SSH and
  K8s projects keep their own rows, of machines and pods, and sessions do
  not move in or out of them.
- An agent Hyla has no logo for can wear one the user gives it: in the
  Info view's Agents card, Choose Image… picks an image file, and the
  sidebar then shows it beside the agent's name. Remove takes it back.

## 3.13.1

- The timeline's bars have soft colours of their own now: a dusty violet
  for what the agent reasons, a sage for what it writes, a sand for the
  tools, a blue for the subagents, an amber for what waits on you and a
  rose for what failed. A bar that runs breathes in its own colour rather
  than blinking in the text's.
- The timeline's header holds the agent's name alone: no program's icon, no
  directory and no branch, which belong to the pane it shows, beside it.
- The timeline reads the agent's records again as soon as the agent works
  again, within three seconds, rather than at the end of the thirty an idle
  pane waits: a new turn shows as it starts.

## 3.13.0

- The timeline reads OpenCode's records: Open Timeline Pane beside an
  OpenCode pane shows its turns, what it reasoned, the tools it ran with
  their times, the subtasks it gave away, and a tool that waits on you.
  Hyla reads OpenCode's store read only, so the running agent goes on
  writing it.
- The timeline reads Codex's records too: its turns, what it reasoned and
  wrote, each command from the call to its output, failed where the exit
  code was no 0, and a turn the user interrupted as failed.

## 3.12.4

- The Pane menu's timeline entry says what it does now: Pane › Open
  Timeline Pane splits a pane, where 3.12.3's entry named only the pane.
- The Pane menu keeps no timeline window: `hyla do timeline.window` opens
  one, for another screen.
- Pane › Open Location… is gone, ⌘L with it: it gave the address bar the
  keyboard only in a browser pane, and did nothing, said nothing, anywhere
  else. A browser pane's address bar still takes the keyboard when it
  opens blank, and a click on it works as before.

## 3.12.3

- The timeline is a pane now: Pane › Timeline (⌥⌘T) splits it beside the
  agent, like a browser pane, and the layout, the zooming, the dragging and
  the closing of any pane are its own. It comes back beside its pane when
  Hyla restarts, it shows the agent of the pane it was split from, and
  asking again puts you in the pane it made rather than splitting a second.
- Pane › New Timeline Window keeps the window of 3.12.0 for a timeline on
  another screen.

## 3.12.2

- Hyla's bot in a group answered a message that @-mentioned another app's
  bot: a connection whose read of its own `open_id` at Feishu failed, as a
  network that fails does, took every bot's mention for its own, and two
  agents went at one task. The bot's identity is kept beside the App Secret
  now, a read that fails is tried again, and a bot that has read none
  leaves a mention of another bot to that bot.

## 3.12.1

- A Tailcat pair code carries the relay's own region again: a relay set
  that names a node by a number, as derper's does, made a code point at a
  region nobody was in, and it reached no machine. A code the CLI makes,
  `hyla tailcat code`, now uses the relay the configuration names, as the
  app and hylad do, instead of tailcat's public relays.
- Settings › Hosts asked its questions on the app's main window, which
  stands behind Settings: the question before a new Tailcat pair code, and
  the word after it, showed where nobody saw them. They ask and tell in the
  Settings window now, as its own pages do.

## 3.12.0

- The Info view has a Timeline card: the turns of the coding agent in the
  pane you are in, each with its tools, reasoning and subagents as bars
  from start to end, a turn that runs reaching now, and the approvals that
  wait or the tools that failed named under their turn. It reads Claude
  Code's and DeepSeek Harness's records; another agent's pane says so.
- The same timeline has a window of its own, Pane › Timeline Window
  (⌥⌘T), or `hyla do timeline.open`. It follows the pane and session you
  are in while it is open.

## 3.11.3

- Antigravity's logo in the sidebar, and beside its plan in Magpie's card,
  is now the coloured one: it was drawn in the window's text colour.

## 3.11.2

- The Antigravity CLI, `agy`, was no agent Hyla knew, so its sessions wore
  no logo in the sidebar and its panes none in their headers. Both now
  wear Antigravity's own.

## 3.11.1

- A plan's provider named Antigravity wore Gemini's logo in Magpie's card
  in the Info view; the card now wears the provider's own logo.
- A picture behind the terminals, with its opacity and how it fills each
  terminal, moved from Settings › Appearance to Settings › Terminal, under
  Terminal transparency.
- A new installation shows the terminals' picture at its full strength:
  it showed at 60%, dim under the text. The slider still dims it.

## 3.11.0

- The Tailcat pair code in Settings › Hosts, and `hyla tailcat code`,
  carried `tailcat://` twice: a phone scanned `tailcat://tailcat://tc…` and
  reached nothing. If HylaPocket cannot reach a machine over Tailcat,
  copy the code again.
- The address Settings › Hosts shows as an example is `192.168.1.5:7473`,
  the port hylad listens on: it said 7297, the port of HylaPocket.
- A `tcp://` listener whose port was taken when hylad started, as by the
  hylad it replaces, tried the port once and stayed off until the
  configuration changed. It now tries again until the port is free; a
  tailcat listener did this already.
- `hyla tailcat` and `hyla p2p` name two ways to reach a machine: a pair
  code over Tailcat, and an address with a password. They share one
  listener, but each command said `p2p:` and pointed at `hyla p2p`: now
  each says its own name.
- `hyla p2p` still printed the Tailcat listener and its pair code, because
  it ran `hyla tailcat`. It now runs the `tcp://` listener: `status`
  prints its addresses and password, and `enable`, `disable`, `port` and
  `password` change it. A tailcat listener is `hyla tailcat` only.
- Settings › Remote Connection › P2P calls the machines reached by an
  address and a password P2P, and only the pair-code group Tailcat.

## 3.10.3

- Installing the `hyla` command no longer asks for a password when it is
  already installed — a link pointing at the app was removed with the user's
  own permissions, failed, and only an administrator could put it back — and
  a failure now says why, not only that it failed.
- `hyla help` lists the other names a command answers to: `p2p (tailcat)`,
  `close (kill)`, `ls (list)`, `read (capture)`.

## 3.10.2

- Every session row keeps the mark's slot, with an agent in it or not, so that
  a project's names line up across the rows that have one and the rows that
  do not.
- A project's name and its sessions' start at one place: the badge and the
  marks share a column, and the rows are no longer inset under the badge.

## 3.10.1

- An SSH machine's or a K8s pod's mark sits on the row's first line, beside its
  name, as an agent's does; the address or command below starts under the name
  rather than under the mark.

## 3.10.0

- **Sync**: the configuration — theme, fonts, keys, agents — kept the same on
  every machine, through a WebDAV folder, an S3-compatible bucket or a GitHub
  repository. The snapshot is sealed with a passphrase where it is written, so
  the server holds ciphertext alone; Hyla pulls at launch, and pushes a change
  half a minute after it is made.
- The sidebar puts each agent's own mark before its session's name, in the
  agent's colour, and the SSH and K8s projects wear theirs instead of a badge.
- `hyla sync` does the same from a terminal: `status`, `push`, `pull`, and
  `set` for the server and the passphrase.

## 3.9.3

- A session row says which agent it runs by the agent's own logo, before its
  name: Claude Code's, Codex's, OpenCode's, DeepSeek Harness's and the rest,
  in each brand's colour, dark enough to read on either window. A session with
  no agent shows no mark.
- The SSH and K8s projects are machines, not folders, and now wear their mark
  before their name as an agent does, in the project's colour, instead of a
  filled badge with a letter.

## 3.9.2

- Sessions made in the default project start in `~`, whatever directory the
  caller was in; before, only a caller that named no directory got there.

## 3.9.1

- Hyla opens on a **default** project: the home folder's, always first in the
  sidebar, whose sessions start in `~`. Opening Hyla shows its latest session,
  and starts one when it has none.

## 3.9.0

- `hyla p2p` is this machine as a host reached by a pair code, and it shows
  the settings it takes: `hyla p2p` alone prints whether hylad listens, on
  which port and with which pair code, and `status`, `enable [port]`,
  `disable`, `port <port>`, `rotate` and `code` set them. `hyla tailcat` is
  the same command, and `hyla pocket` still prints the code a phone scans.

- The `hyla` command says what it takes: `hyla help` groups the commands,
  `hyla help <command>` and `hyla <command> --help` print one, `hyla help
  all` every flag, `hyla help --markdown` the reference, and `hyla
  completions zsh|bash|fish` completes them. A misspelt command says so and
  exits 2 instead of opening the app; `hyla status` prints a header
  (`--no-header` for a bare row), and `hyla events --once` says whether the
  target closed or the timeout came.

- The docs no longer list `remote-updates`, which no release has had since
  hosts left, nor the `host` key the configuration file never had: another
  machine is an SSH session the app adds.

- The website has a new landing page: a dark, orange-lit hero whose art is a
  wall of live session panes drifting past an eye line that lights the one
  needing you, with dust over it; the window tilting into place as it scrolls
  in, a terminal that plays a turn, and the features as a bento that marks
  which come from Kero and which are Hyla's. The window and the Android
  client are shown as they are, screenshots and all. Its download page adds
  **HylaPocket** for Android, whose APK comes from its releases. The docs
  gain pages for what Hyla adds to the terminal it forked — files, drag and
  drop, remote machines and Tailcat, Pocket, appearance and the frog — in
  English, Japanese and Chinese, and the wordmark on the site says what
  Hyla is: 雨蛙, the tree frog.

## 3.8.1

- Hyla keeps its own directory, configuration file and variables alone: it
  no longer moves a Kero's directory or configuration into place, reads
  `KERO_*` as `HYLA_*`, answers `kero` names in its settings, removes a
  Kero's command, skills, hooks or service, or exports `KERO_SESSION` and
  its like to panes. A Kero on the same machine is left as it is, and one
  installed beside Hyla keeps working.

## 3.8.0

- Settings › Remote Connection › Tailcat takes machines reached by a pair
  code again: a name, the code (`hyla pocket code` on that machine prints
  it, or its QR code as a phone reads it) and its listener's port, 7473
  unless it names another. Their sessions show in the sidebar as an
  address's do, read and written through the relay the code names.
- Tailcat is always on, and its relay heads the group: the switch that
  turned it off is gone, and `tailcat-relay`, which both the machines added
  and this machine's listener go through, is a field of the settings now,
  read by the app as by hylad.
- The Remote Connection page names its groups above their panels, as the
  other pages do.
- **HylaPocket** lists each session's project, and makes a new session in
  one: a host that runs hylad gets both with its next update.

## 3.7.0

- Settings has a page for reaching machines: **Remote Connection**. It holds
  **Tailcat**, which keeps its relay and pair code, and **P2P**, which is
  new: this machine as a host on its own network, with a password instead of
  a relay. `hyla pocket tcp enable` starts the listener (`listen =
  tcp://:7297`, its password `listen-token`), `hyla pocket addr` prints the
  address, `hyla pocket token` the password, and Settings › Remote
  Connection › P2P draws a code carrying `tcp://host:port?token=…`, which
  the app's address field takes whole. The connection is plain HTTP, so use
  it on a network you trust, or behind a TLS proxy.
- Another machine that runs Hyla shows its sessions in the window: add it in
  Settings › Remote Connection › P2P machines by its address and password,
  with the code above pasted in whole if you like, and its projects,
  sessions and terminals appear in the sidebar under its name, its Files
  panel with them. It is a machine to reconnect to and to remove, not one to
  restart or update.
- **HylaPocket**, an Android client made from rexpocket, reads this machine's
  sessions on a phone: by a Tailcat pair code, or, on a network you trust, by
  the address and password of a tcp listener, whose code carries both.
- Hyla no longer makes a machine a host of its own over Tailscale: the
  `tailnet://` and `tailnet-serve://` listeners and `listen-allow` are gone,
  and a host is reached over SSH, WSL or a Tailcat pair code. `hyla hosts`,
  `hyla clients` and `hyla -H` are gone with them: `hyla hosts tailcat` and
  `hyla hosts pocket` are `hyla tailcat` and `hyla pocket`, and SSH is the
  SSH project's terminal, where `ssh` runs as anywhere else. A configuration
  that still names those listeners or hosts is reported by `hyla config
  check`.
- A project's sessions keep the order the user drags them into: a session's
  row dragged onto another row of its project goes above or below it, a line
  saying where it lands, and the sidebar remembers the order across runs.
  The sessions the user has not moved follow in **Order By**'s order. The
  SSH project's machines and the K8s project's pods drag the same way, their
  terminals with them. A project's name now lands on the side of the row the
  pointer is on, where before it went below it wherever it was let go.
- A Feishu card of a turn in progress says what the agent's newest tool call
  is about, under the tool and its count: the command a shell runs, the file
  a read or an edit takes, the pattern a search looks for, and the address a
  fetch opens, as one line of the call's arguments. A call whose arguments
  say nothing of the kind keeps the line it had.
- A host that runs hylad gets these with its next update.

## 3.6.5

- The sidebar's **+** is a menu of the ways work begins: **New Session**,
  **New Session in Home**, **Open Project…**, **Add SSH Host…** and **Add
  K8s Pod…**, each with its icon. The foot keeps the palette, Settings and
  the counts of what wants a look, so it stays quiet.
- A Tailcat key keeps the region it picked: the app, `hyla hosts tailcat
  code` and the host's listener name the same relay now, where a code made
  for another relay reached nobody. A listener that could not join its
  relay, as when the network is not up as hylad starts, tries again with a
  longer wait each time, rather than giving up until the settings change.
  A connection that times out says which relay and port did not answer,
  and that the host's pair code may have changed.
- A host that runs hylad gets these with its next update.

## 3.6.4

- A group's message acts only when it @-mentions **this** bot: a message
  that @-mentions another bot, as another assistant, is no longer taken
  for one of its own. The bot reads its own name and open_id as Feishu has
  them, and answers a mention of its own alone. A host that runs hylad
  gets the rule with its next update.
- The toolkit the window draws with, MyGo, goes from 0.8.4 to 0.9.0: a
  scrolling pane no longer rebuilds and reshapes every row on every frame,
  and a label that is translated is looked up rather than matched again.
  A profile of ten seconds of a terminal's frames allocates about a third
  less, and Hyla's own shortcut glyphs are written once.

## 3.6.3

- A turn in Feishu shows as one card: the bot sends it as the turn starts,
  with a header that says it runs, the tool it runs and the words it
  writes as they come, and the same card takes the answer as the turn
  ends, in the state's color and icon. The user's message keeps its text,
  with the `OnIt` reaction while the turn runs. A turn in a group's topic
  sends its card into the topic, as its prompt came.
- A turn of `feishu-run = command` has that card whatever agent runs it:
  an OpenCode one had none, and its chat saw the answer alone. OpenCode's
  words and tools now come from a server of Hyla's own as the agent writes
  them, rather than a step at a time; a long tool no longer leaves the
  card with the time it has run alone.
- An answer Feishu would not take, as a card it refuses to update, comes
  as a card of its own, so the answer is never lost.
- **Settings › Feishu › Card update interval** is what it says: how often
  a working card takes the turn's new text, which nothing read before.
- `feishu-card-body` is gone: a configuration that still names it keeps
  working, and the switch did nothing.
- A host that runs hylad gets the new cards with its next update.

## 3.6.2

- **Info**'s folder card opens the folder in **Zed**, beside Hyla, through
  Zed's CLI, or its app where the CLI is not installed, in place of a file
  pane of Hyla's that gave the folder nothing the editor the user already
  runs does. Another machine's folder keeps no such button: its files are
  that machine's.
- The row of a machine in the SSH project offers **Disconnect Host**: it
  ends the terminal the machine runs `ssh` in and leaves the row, where a
  click starts a new one. A machine with no terminal has nothing to
  disconnect, and the item is disabled there.
- **Remove Host…** on a Tailcat host takes the host out at last, where
  the question searched the configuration's hosts and left this one in
  place for good. Its row no longer offers an edit of its address, a pair
  code that is a secret, nor the **Remote control** switch of a
  configuration host.
- **Settings › Hosts › Tailcat**'s switch, **Use Tailcat to Reach Other
  Hosts**, stays off once the user turns it off: a configuration that
  named a Tailcat host turned it back on in the same frame, and off now
  drops this computer's listener too.
- A Tailcat host that cannot be reached no longer crashes the app, which
  took the failed dial for a new connection.

## 3.6.1

- The sidebar's top bar has a button that folds every project at once,
  and unfolds them all once all are folded. A folded project stays folded
  across runs.
- **Info** shows its cards of the working directory, the processes, the
  ports, Magpie and Feishu, and a click on a card's header folds it, or
  unfolds it, so that a card below comes into view. The app keeps the
  cards folded as the user left them.
- The side panel's header no longer repeats the folder path: the Info
  view's first card names the folder, the Files view names it in its
  tree, and the tabs' buttons get the room.

## 3.6.0

- **Settings › Appearance** offers four backgrounds unlike the washes:
  **Ember** runs from dark brick to firelight, **Tidal** from water to a
  pale horizon band to night at a corner, **Umbra** is indigo with a faint
  moon, and **Static** a teal field ruled like a teletype's paper. A wash
  may now turn its gradient and draw a scene under the cards, and the
  tiles in Settings draw each the same way. **Plain**, for none, stands
  after them.
- An SSH machine's row and a K8s pod's row follow **Settings › General ›
  Sidebar rows** as a session's does: the detailed row puts the address,
  or the command, on a second line over the row's width, and the compact
  row keeps it on one line beside the name, in place of a row that was
  always two lines tall.
- The sidebar's hierarchy keeps its order in greys: a project's name is a
  muted grey, lighter than its sessions' names, and a group's name is
  lighter again.
- A wheel's scrolls over a pane set one timer, not one per scroll, and
  tell the host that the user is there once the wheel rests, not at each
  of the hundreds a trackpad sends, whose frames held the terminal up.
- A prompt sent from Feishu while the agent works waits its turn in a blue
  card titled 加入请求队列，请等待 (Added to the queue), which goes when its
  turn begins, or when /stop ends it.
- hylad builds for Windows again: the profile signals it listens to on
  Unix are Unix's alone.
- /stop in a group thread drops the prompt that waited there, with its
  blue card, and does so even when the chat's session is gone.
- A configuration that is a symlink, as one kept in dotfiles, reads what
  another program last wrote through it, so the app and hylad apply the
  same changes.
- The app shows and holds the settings as the file keeps them after it
  saves them, so a value it corrects no longer differs from the file.
- A filter list that fails to download or compile is tried again after a
  wait, which doubles with each failure up to a day, rather than leaving
  every page without ad blocking until the list settings change, or
  downloading the list at every page.
- A Feishu chat whose session is gone unbinds the chat from a group
  thread as from the chat itself, so its next message starts afresh
  without /new.
- The turns of several Feishu chats write their bindings one at a time,
  so a restart no longer finds a half-written file.

## 3.5.5

- Closing a session from the button on its row asks first while a program
  other than the shell runs in it, as the menu does: one wrong click no
  longer ends a working agent. Closing all of a project's sessions says
  how many end.
- Removing a host, an SSH host or a K8s pod offers Undo, which puts it
  back where it was.
- A host that runs another version of Hyla says which side is older:
  only one of them is updated from here, and the other says what
  to do. Waiting for Hyla on a host that restarted says so once
  it did.
- When Hyla's background service does not stop, Hyla says why instead of
  waiting forever; a host still being reached has a row of its own in the
  sidebar.
- The quick terminal says when it can't reach the service, with Try
  Again, instead of spinning.
- The sidebar's hierarchy reads top-down: a project's name outweighs its
  sessions, a long session name keeps its room, and its details stand on
  one line. Dark and light themes lay rows out alike. Picking a session
  from **Go to Session** (⌘P), or the one that needs you (⌘J), unfolds
  its project.
- The first screen offers **Connect a Machine…**, and the sort menu's
  headings say what they group and order by.
- Japanese and Chinese no longer leave English sentences in the window.

## 3.5.4

- Hyla starts hylad when it finds none answering, as after **hyla daemon
  stop**, a crash, or a login that opens Hyla before its daemon: it shows
  the sessions instead of a host that needs starting, and keeps trying
  while a slow start takes.
- A hylad whose socket went but still holds its lock answers nothing, and
  Hyla starts none beside it: it stops that hylad, which saves its
  sessions for the one that starts in its place. A process that holds the
  lock and is not hylad is left alone, and Hyla says which pid it is.

## 3.5.3

- Files and folders dragged from this machine onto the pane of another
  machine go to the directory the pane's program runs in, as scp puts
  them: where the shell is, or where an agent in it went. Their paths
  there are pasted into the program, which reads them as a drop there's.
  A file of a name that is there already goes beside it, as a Finder's
  save does. Hyla on the host must be updated for it.
- Files dropped on a pane of this machine paste their paths into the
  program in it, as a drop on a terminal window does: the file stays
  where it is.
- A session, an SSH host's row or a K8s pod's row shows a close button
  under the pointer, in place of its status: it ends the terminal at
  once.
- A project that holds a session waiting on you wears the color of
  attention in the sidebar, even folded away.
- A host's name reads as a section's title: "Dev Box" for "dev box".
- A terminal can show its own background picture, apart from the window's:
  **设置 › 外观 › 终端背景图**, or `pane-image` and `pane-image-opacity`.
  The picture shows under the text, in place of the window's background,
  as wide as the card from its top; **铺放方式**, or `pane-image-fit`, fills
  a card as a macOS desktop picture's options do: fill, fit, stretch,
  center or tile.
- Switching sessions animates: the session coming in fades in and lifts a
  little, springing, while the one it leaves blurs and fades away over it.
  **设置 › 外观 › 切换会话动画**, or `session-switch`, chooses the
  animation, as a slide transition's: dissolve (the default), slide from
  the right, push, cover, zoom, or none.

## 3.5.2

- **SSH 主机** and **K8s Pods** rows offer **重连主机** in their menu: it
  opens a new terminal in place of the one the row had, whether it still
  runs or has ended, as when ssh or kubectl exits with the connection.

## 3.5.1

- Hyla's Feishu bot keeps a chat's coding-agent conversation across a
  restart, in `feishu-chats.json`: every message of the chat goes on with
  the conversation before it, instead of starting a new agent session
  under the chat's session and losing the context.

## 3.5.0

- **Settings › Appearance › Sidebar background** puts a picture of this
  machine behind the sidebar's sessions: as tall as 80% of the sidebar,
  vertically centred and against its left edge, and cropped by the
  sidebar where it is wider.
- **Picture opacity** dims the picture, 35% by default and 0 for none,
  so that the sessions stay easy to read.

## 3.4.0

- **Settings › Appearance › Window material** chooses what the window's
  translucent background is made of: the sidebar's, a window's, a
  popover's, **Plastic** (a frosted content background), Liquid Glass as
  the Dock's, or clear glass.
- **Settings › Appearance › Background** adds **Dock**: Liquid Glass
  under a thin veil, as the Dock's own background.
- **Settings › Terminal › Terminal blur** blurs what shows through
  translucent terminals, and **Terminal material** chooses Liquid Glass,
  **Plastic** or clear glass for it.
- The **Dusk** background is gone, too close to **Petal**; a
  configuration that names `dusk` gets Petal.
- Quitting Hyla always quits, quickly.

## 3.3.2

- **Settings › Terminal › Weight** offers **Thin** and **Extra Light**
  beside the other weights, for terminals drawn in JetBrains Mono Nerd
  Font.

## 3.3.1

- **Add K8s Pod** at the foot of the sidebar opens a terminal running a
  `kubectl exec` command, such as
  `kubectl exec -it web-0 -n prod -- /bin/bash`: kubectl runs on this
  computer, with your kubeconfig, and the pod needs no Hyla. The pods
  live in one **K8s Pods** project, each a row with its name over the
  command; a click shows its terminal or starts one, **+** adds another,
  and a right-click removes one.

## 3.3.0

- **DSH** (DeepSeek Harness) is a coding agent Hyla knows: the sidebar
  shows it working, waiting for an approval or idle, it resumes after a
  restart, and a Feishu chat can run it with `/new <project> dsh`. Its
  chats start the session DSH makes and continue it.
- **Settings › Terminal › Fallback font** adds the fonts Hyla's terminals
  draw what their font lacks with, such as Chinese, in the order they are
  tried; the configuration file sets them with `font-fallback`.
- **Settings › Terminal › Cell width** widens or narrows the terminals'
  cells from 0.8 to 2 times the font's, without changing the size of the
  text; the configuration file sets it with `cell-width`.
- The quick terminal is <kbd>Control</kbd> <kbd>`</kbd> on every platform,
  as Ghostty's documentation gives it, so it no longer takes
  <kbd>Control</kbd> <kbd>Shift</kbd> <kbd>T</kbd>, which terminals paste
  with. A keybind of your own keeps it.
- Removing a Hyla host in **Settings › Hyla Hosts** works again.

## 3.2.0

- **Add SSH Host** at the foot of the sidebar opens a terminal running ssh
  to a machine: an address as ssh takes it, such as
  `root@example.com:2222`, and a name. The machines live in one **SSH
  Hosts** project, each a row with its name over the address; a click
  shows its terminal or starts one, **+** adds another, and a right-click
  removes one. Nothing runs on the machine but an SSH server: no Hyla is
  needed there, and ssh uses your `~/.ssh/config`, keys and agent.
- **Settings › Hosts** is **Settings › Hyla Hosts** now, in all three
  languages, so that it does not read as the sidebar's SSH hosts.
- A host added in **Settings › Hyla Hosts** shows a row of its own in the
  sidebar while it has no project there, its name over the address it is
  reached at; a click starts a session on it, rather than the host
  staying hidden until one of its projects comes.
- **Settings › Terminal › Font features** sets the font's OpenType
  features, as Ghostty's `font-feature`: `ss01` or `+ss01` turns one on,
  `-calt` off, `cv05=2` picks an alternate; the preview shows them too.

## 3.1.3

- The sidebar's detailed rows show a session's second line again: its
  status message, else its branch and changes, else its folder. **Settings
  › General › Sidebar rows** keeps the choice, detailed or compact.
- The quick terminal drops onto Hyla's panes instead of across the whole
  screen: as wide as them and half the window tall, at their top left.
  With Hyla's window hidden or minimized, it still drops from the top of
  the screen.
- It has a shortcut by default now: **Control+`** (⌃` on a Mac), as
  Ghostty's quick terminal does, and it works in every app. **Settings ›
  Keyboard** gives it another, or none.

## 3.1.2

- A Feishu chat whose agent is Pi or Gemini shows what the turn used in
  its card's footer too. Their turns run with the JSON their CLIs print
  (Pi's `--mode json`, Gemini's `--output-format json`), which names the
  answer, the model, the tokens and the context, as OpenCode's and
  Codex's do.

## 3.1.1

- A Feishu chat whose agent is OpenCode shows what the turn used in its
  card's footer again. The turn now runs with `--format json`, whose
  steps name the tokens it took, gave and cached, and the context they
  make. Codex's turns do too, from their `turn.completed` usage. An agent
  that does not say how much its model holds shows the context without a
  size, as `ctx 61.8k`.

## 3.1.0

- Hyla's icon is orange now, and its frog is a red-eyed tree frog: red eyes
  with a black slit. The pet on the window's edge wears the same colours
  and eyes. Development builds keep the green icon, so they still stand
  apart from the installed Hyla.
- **The default port of hylad's network listeners moved from 7373 to
  7473**, so that Hyla and Kero can run on one machine side by side. A
  host that listens on 7373 keeps working when its `listen` address names
  the port (`tailnet://:7373`); a host added as plain `http://name` now
  asks for 7473.
- Settings › Appearance calls the pet "Hyla, the tree frog" (小树蛙 Hyla,
  アマガエルの Hyla).

## 3.0.0

Hyla was called Kero up to 2.1.37, and this release renames it: the app
is **Hyla.app**, the command `hyla`, the daemon `hylad`, the server build
`hyla-server`, and settings and sessions live in `~/.config/hyla`
(`~/Library/Application Support/hyla` on macOS, `%AppData%\hyla` on
Windows). The website stays at kero.sh for now.

- **Your settings and sessions carry over.** The first Hyla to start
  moves the directory of 2.x to the new name, and `KERO_*` environment
  variables are read as `HYLA_*`, so hooks and scripts written for Kero
  keep working. The `kero` command of 2.x, its skill, its plugins and its
  service are replaced by Hyla's.
- **2.x does not update itself to this release.** Install Hyla once from
  the releases page; later releases update as before. A server build of
  2.x on another machine: run install-server.sh again, which removes the
  old install and keeps its settings and sessions.
- The update key is the same, so a release signed for Kero verifies as
  Hyla's.

## 2.1.37

- OpenCode works as the agent a Feishu chat runs. A prompt in the
  background found no program, as hylad did not look where OpenCode
  installs, and a turn now continues a session of OpenCode's own, as
  OpenCode asks. On another machine, this works once that host gets
  this update.
- A command of a chat gets its input only when it asks for it, as
  Claude Code's permission tool does, so a turn no longer waits for an
  input no one ends. **Settings › Feishu › How a prompt runs** keeps the
  choice it shows.
- Codex works as the agent a Feishu chat runs. Its turns run with their
  events, which name the thread the chat continues and hold the agent's
  messages alone, without the banner and the tokens line. A chat whose
  thread Codex no longer knows starts anew rather than failing every
  turn.
- A chat's window shows the turns Hyla ran for it, also when the agent
  is OpenCode, Codex or Pi, whose own transcripts Hyla does not read: it
  showed none of Codex's and Pi's before.

## 2.1.36

- A Feishu card whose answer asks the chat to choose from a list of two or
  more options shows the question and the options as buttons, with a field
  for an answer of its own. A click answers the agent with the option's
  text, as /answer does. A question takes one answer.
- A message sent to a Feishu chat while a turn there still runs waits for
  it, one deep, and runs as that turn ends: it is no longer refused with
  "Hyla is still working on the last message there". A command, as /status
  or /stop, runs at once, and /stop drops the message that waited.
- A pane that the agent draws as a screen of its own, as OpenCode's, is
  answered with the turn's text: the bot waits for the turn to end, and
  replies with the answer under the prompt, without the rows of the
  agent's thinking and the terminal's.
- The bot logs each message as it arrives, so a chat that gets no answer
  tells where it stopped.
- A pane's chat shows only where it was opened (a session's menu › Open
  Chat), not in every pane while Feishu is on.
- A login shell whose profile starts a program that outlives it, as a
  prompt's, no longer holds hylad at its start: the bot and the sessions
  come back.
- The gap between the panes and the side panel is half what it was.

## 2.1.35

- Feishu has its own page in Settings, with a YOLO mode (feishu-yolo). In
  YOLO mode, which is on by default, the agents from Feishu run every tool
  without asking. Settings › Feishu shows the app, the connection, who may
  use it, the run mode, the agent and the YOLO modes of each agent.
- In the command mode, Claude Code asks the chat before it runs a tool
  beyond its permissions: the card names the tool, and its buttons allow
  it once, allow it for the session, or refuse it. With YOLO on, it asks
  nothing.
- A turn shows on the user's message: the message takes an "OnIt"
  reaction as the turn starts, and gives it back as the answer comes.
- The answer's card has a footer under a rule: the state in a colored
  tag, the model, the tokens the turn took and gave, the cached tokens,
  the context used, and the time. The card shows only the values that it
  knows.
- Feishu no longer shows Claude Code's warning that it received no input,
  and no longer fails a tool with "AbortError: Stream closed".

## 2.1.34

- The Files tab shows each file and folder with the icon of its kind.
- The Files tab makes, renames and deletes files. A row's menu (right
  click) makes a file or folder in its folder, or renames or deletes the
  row; the buttons above the tree make a file or folder at its top, and
  fold the folders open. A local file deleted goes to the Trash; a file
  on a remote host is deleted for good, as hylad has no trash there.
- A file opened as an image shows as an image, and its header opens it
  in a file pane or in a program. A file's text follows the file as it
  changes, and a click on it again shows the viewer once its button
  hides it.

## 2.1.33

- The side panel has an Info tab (⌥⌘I): the focused pane's working
  directory, with buttons to copy it, show it in Finder, or open it in a
  file pane or an editor; the processes of its terminal, with their ports,
  which a click opens in a browser; and, when Magpie runs on this machine,
  its usage: today's calls, tokens and cost, the cache hit rate, the plan
  windows closest to their limits, and the latest call.
- Sessions no longer come back with many "restored" lines. A restore
  marks one, once. And two hylads no longer stop each other: the app stops
  a hylad of an older Hyla as it connects to it. hylad's log says who asked
  it to stop.

## Upstream releases

Upstream's notes for 2.1.22 to 2.1.24, which this fork has.

## 2.1.24

- On macOS, dragging Hyla's window by its top no longer makes it
  shake.

## 2.1.23

- On macOS, Hyla keeps its place in the Dock after it updates itself.

## 2.1.22

- With no session open, Split Right (⌘D) starts one. Thanks @iamvicliu
- Images a program like Pi showed no longer stay over the screen once
  it clears it, as with Pi's `/new`. Thanks @jorben for the report
- After Hyla relaunches to use a newer hylad, quitting it quits it
  instead of leaving it stuck open.

## 2.1.21

- In a narrow sidebar, a session's time, and its ⌘ number while you
  hold ⌘, show whole beside a long name, which ends in an ellipsis
  instead. Thanks @jamdaniels for the report

## 2.1.20

- A quick terminal drops down from the top of the screen over any app
  and goes back up when you press its shortcut again. Give it a
  shortcut in Settings › Keyboard (**Quick Terminal**); **View › Quick
  Terminal** and the menu bar icon open it too. Its session keeps
  running while it's hidden.
- On Windows, an agent finishing in the session you have selected
  shows its notification while another app is in front. Thanks @Maasea
  for the report
- Return presses a confirmation's action, such as Close Pane, as its
  ↩ says. Thanks @iamvicliu
- On a Mac, after Hyla updates itself, quitting an app you started in
  a pane no longer ends every pane's shell.

## 2.1.19

- **Session › New Session in Worktree…** (⌘⌥T) starts a session on a
  new branch in a git worktree of its own, so agents working side by
  side don't trip over each other's changes. Closing the session offers
  to remove the worktree. `hyla new --worktree <branch>` does the same
  from the command line.
- Hyla remembers the conversations of Claude Code, Codex, Pi and
  OpenCode that ran in its panes, so you can resume one after its
  session is closed: ⌘P lists recent ones, and **Session › Resume
  Conversation…** (⌘⇧O) lists them all. Turn on Settings › General ›
  **Session history** to list them at the bottom of the sidebar too,
  under **Ended** and **Archived**. `hyla history` and `hyla resume` do
  the same from the command line. Thanks @ak4duy
- Drop folders onto the sidebar to open them as projects. Thanks
  @p1xelll
- Dragging the sidebar's empty space moves the window, as the top bar
  does. Thanks @jamdaniels for the request


## 2.1.31 (smallnest/hyla)

- A pet stays on the window's edge while Hyla is in front: it no longer
  goes behind the window as the app comes forward, which hid it where it
  stood at the window's bottom edge. It goes as another app comes
  forward, and comes back with Hyla.
- This release has everything 2.1.30 has, whose notes follow.

## 2.1.30 (smallnest/hyla)

- A Codex pet no longer loses its lower part under the window: it shows
  whole on the window's edge, and stays on the edge as the window is
  dragged near the top of the screen, where the screen keeps its window
  below the menu bar. Where the screen leaves no room for it above, it
  stands at the window's bottom edge.
- A session that waits shows as the pet's waiting row, and a pat shows
  the pet's wave.
- This release has everything 2.1.29 has, whose notes follow.

## 2.1.29 (smallnest/hyla)

- The Tailcat settings in **Settings › Hosts** say what they do: **Use
  Tailcat to Reach Other Hosts**, **Remote Tailcat Port**, **Provide
  Tailcat Service** and **This Computer's Tailcat Listener Port**. The
  pair code has a **This Computer's Pair Code** label above it.
- This release has everything 2.1.28 has, whose notes follow.

## 2.1.28 (smallnest/hyla)

- Reaching hosts over **Tailcat** again: this release has the feature. A
  host that listened on Tailcat stopped when its configuration file
  wrote **Listen** before the Tailcat setting; hosts get the fix with
  their next update.
- `hyla daemon status` no longer crashes when hylad runs on this
  machine alone.

## Unreleased (smallnest/hyla)

- While the window is translucent, the sidebar's rows and the cards let
  the desktop through as much as the background does, so that it shows
  through the window rather than only at its edges.

## 2.1.21 (smallnest/hyla)

- A **quick terminal** drops down from the top of the screen over any
  app, as Ghostty's does. Give it a shortcut in **Settings › Keyboard**,
  which works in every app, or bind it in the configuration file. It
  keeps a session of its own while it is hidden.
- **Background blur** off now leaves the background translucent, as the
  setting says: it used to make the window opaque.
- Return presses the action of a confirmation, such as **Close Pane**,
  though Cancel comes first. Thanks @iamvicliu.
- On Windows and Linux, Hyla tells when an agent finishes in the
  session you watch only while Hyla is the app in front, as on macOS.

## 2.1.20 (smallnest/hyla)

- This release has everything upstream's 2.1.19 has, whose notes
  follow. The **Ended** section of the sidebar now lists the
  conversations that this 2.1.19 records, so it works for every
  conversation, on every host, and a conversation leaves the list when
  it runs again.
- **Quitting Hyla** can end this computer's sessions and their programs,
  and stop hylad, as **Quit and End All Sessions** does: set
  `quit-ends-sessions = true`. It asks first while a program runs.
- The window takes a **window-opacity** and a **window-blur** setting:
  how much the background wash covers, 0 to 1, and whether the desktop
  behind it is blurred.
- **Hyla the frog** stays in the window, and follows your sessions.
  `pet = false` hides it, and `pet-offset` sets where it stands.
- The sidebar groups sessions by project, with an icon for each, and
  sorts them by date or by name, or in the order you drag them to.
- The side panel has a **Files** view and a **Changes** view. ⇧⌘E shows
  or hides the panel, and ⌥⌘F goes to Files.
- The question that **Quit and End All Sessions** asks takes a click or
  Escape, and **Cancel** closes it.
- Chinese text keeps its monospaced font on Windows. Upstream took this
  fix out of 2.1.19; this fork keeps it.
- The window has more strings in Japanese.
- Updates come from this fork's releases again, and they take their key
  from this fork.

## 2.1.19 (smallnest/hyla)

- **Session history**, off until you turn it on in **Settings › General**,
  or with `session-history = true`: when Claude Code, Codex, Pi or OpenCode
  ends, Hyla keeps its conversation, in an **Ended** section at the bottom
  of the sidebar. A click on one starts a session in its folder that
  resumes the conversation; **Archived**, below it, holds the ones you put
  aside. Hyla keeps the last 50 of each, from every host, and the
  section's menus resume, archive, restore, copy or delete them. Ended
  sessions of this host come with the next update of hylad. Thanks
  @ak4duy
- Hyla the frog has the colors of the icon's frog.
- The question that **Quit and End All Sessions** asks no longer takes
  Return, which a program may be reading: it takes a click or Escape, and
  **Cancel** closes it.
- The window has settings in Japanese.

## 2.1.18

- A row above the tree of the **Files** view picks what a click on a
  file does: show it under the tree, open it in a file pane with Hyla's
  editor and its syntax highlighting, or open it in the host's editor.
  Hyla keeps the choice.
- This release also has what upstream's 2.1.18 has, whose notes
  follow, credited to those who reported it.
- This release takes in upstream's 2.1.15 to 2.1.17, whose notes follow:
  Hyla's icon in the menu bar and the menu it opens, `hyla events`, the
  browser's snapshots and saved cookies, programs that can ask for the
  microphone and the camera, and Japanese.

## 2.1.14 (smallnest/hyla)

- The side panel has a **Files** view beside **Changes**: a tree of the
  session's folder, each file opening under it as its text, with syntax
  highlighting, or as its image. It lists folders on the session's own
  computer, a remote host's as easily as this one's, and hides `.git`.
- **Open in a File Pane** shows a file of the Files view in a pane of its
  own, in the app's editor, colored by its language. The pane comes back
  after a restart, as a browser pane does. **Open in the Host's Editor**
  still runs `$EDITOR` for the files an editor reads better than a view.
- The panel's tabs switch on a click again: a click started a drag of the
  window.
- **View › Toggle Side Panel** (⇧⌘E, Ctrl+Shift+E on Windows and Linux)
  opens the panel on the view you saw last, and closes it. **Toggle
  Files** (⌥⌘F, Ctrl+Alt+F) goes straight to Files.

## 2.1.13 (smallnest/hyla)

- Open a project by dropping a folder into the sidebar: drop one or more
  folders on it, and Hyla opens a session in each project not open yet.
  Files, folders it cannot read and macOS app bundles are refused, and
  folders always open on this computer, also with a remote session
  selected. Thanks @p1xelll
- Hyla the frog sits on the window's edge: it hops when a session needs
  you, reads along while an agent works, and dozes when all is calm.
  Drag it along the edge, or turn it off in **Settings › Appearance**.
- A **Sort and Group** menu in the sidebar orders sessions by when they
  were created, and groups them by project, with a colored initial for
  each project. Drag a project's name to reorder the sidebar, and fold a
  project to hide its sessions.
- **Settings › Appearance › Background opacity** goes from 0% to 100%,
  with a blur toggle, so the window can be see-through or solid.
- A new setting `quit-ends-sessions` ends this computer's sessions, and
  their programs, when you quit Hyla, as **Quit and End All Sessions**
  does. Other computers' sessions keep running.
- Remote hosts find `hyla` when the path to it has a space in it, on
  macOS and Windows, whose `sh` is bash and splits a list of paths at
  spaces.

## 2.1.18 (egoist/kero)

- On a Mac, programs run in Hyla can use the microphone and the camera,
  and control other apps: macOS asks first, as it does for other
  terminals. Thanks @jamdaniels for the report
- Hyla reaches SSH hosts with the SSH agent your shell sets up, such as
  1Password's, as `ssh` in a terminal does. Thanks @frankittee for the
  report
- **Close All Sessions** in a project's menu ends every session in the
  project and keeps the project. Thanks @netube99
- Pressing Command while a trackpad scroll is still coasting no longer
  changes the font size. Thanks @iamvicliu

## 2.1.17

- Codex 0.164's panes resume their own conversations after hylad
  restarts, now that one Codex app server runs every pane's hooks. On
  another machine, this works once that host gets this update. Thanks
  @voidyuu for the report
- `hyla browser snapshot` prints what a page shows as roles and names,
  each element with a ref that `click`, `type` and the rest take with
  `--ref`. `hyla browser screenshot` works on a pane not on screen, and
  `hyla browser cookies save` and `load` keep a browser's sign-ins, as
  Playwright's storage state or a `cookies.txt`.
- With Hyla's icon showing, Command+W and the close button close the
  main window rather than hide it, and Hyla keeps running in the menu
  bar or the notification area.
- macOS 27 no longer runs an AutoFill helper process for Hyla.

## 2.1.16

- **Settings › General › Show app icon** on a Mac puts Hyla in the Dock
  and the menu bar, the Dock only, or the menu bar only. Windows and
  Linux always show it in the notification area. Its menu opens Hyla
  and Settings and checks for updates. While the icon shows, closing
  the window keeps Hyla running there.
- `hyla events` prints what happens to sessions and panes as it
  happens, such as a pane coming to need you, so a script can follow
  every agent without polling `hyla status`. On another machine, it
  works once that host gets this update.
- macOS no longer runs an AutoFill helper process for Hyla.

## 2.1.15

- yazi's image previews show the image, not a box of placeholder
  characters, locally and over SSH. Thanks @voidyuu for the report

## 2.1.14

- On a Mac, Command+Left and Command+Right go to the start and end of
  the line in the shell, as in Ghostty. Thanks @eliottwantz
- Hyla speaks Japanese: pick it under **Language** in Settings.
- Powerline's rounded separators in prompts fill the line's height,
  with no gap when the line height is above 1.
- On Linux, closing Settings no longer closes the app.

## 2.1.13

- Mouse clicks and drags work in herdr and other apps built on
  crossterm, locally and over SSH.
- Programs that change what Backspace or Alt sends, or how the keypad
  works with NumLock, get the keys as they asked for them.

## 2.1.12

- Pasting an image alone, such as a screenshot, into a pane pastes the
  path of a file with it, which agents like Claude Code attach as an
  image. Before, it pasted nothing. Thanks @jorben
- **Settings › Terminal › Font** lists every monospaced font you have
  installed, such as Nerd Font builds, not only the common ones.
  Thanks @smallnest
- The Changes panel no longer closes the app when it shows Python code
  with a single-quoted f-string, such as `f'{x}'`.

## 2.1.11

- You can drag the terminal's scroll bar. It shows when you scroll or
  point at the right edge of a pane, even at the bottom, widens under
  the pointer, and fades out a second after you stop.
- In panes on Windows, Ctrl+C ends programs such as `vite` or
  `ping -t`. Windows hosts get it with their next update.

## 2.1.10

- On Windows, pasting with Ctrl+V into a text field, such as a host's
  address in **Settings › Hosts**, pastes once, not twice.

## 2.1.9

- On a Mac, Command+Backspace clears the line you're typing in the
  shell, as in Ghostty. Thanks @eliottwantz

## 2.1.8

- With the Tailscale app on a Mac, **Settings › Hosts › Let other
  machines connect** no longer says Tailscale isn't running when it is,
  and hylad listens on your tailnet as it should.

## 2.1.7

- Hyla can update a host that runs the Hyla desktop app, not only the
  server build: turn on **Settings › Hosts › Let them update Hyla here**
  on that computer (`remote-updates = true`), and its project in your
  sidebar shows **Update** when it's behind. The app there updates,
  relaunches and restarts hylad. It's off unless you turn it on, and the
  host needs 2.1.7 itself, so update it there once more first.

## 2.1.6

- A session open in Hyla on two machines no longer takes the size of a
  machine you've walked away from: Hyla sizes it for the one you're at,
  and gives it back to the other as soon as you return there or this one
  quits or sleeps. Hosts get it with their next update.
- Panes and sessions on a Windows host are named by their folder
  (`mygo`), not its whole path (`C:\Users\you\dev\mygo`).

## 2.1.5

- A session open in Hyla on two machines takes the size of the one you're
  using, the one you last typed, scrolled or switched to the session in,
  rather than of the last to resize it. Resizing a split on one machine
  no longer cuts off the bottom of the pane on the other. Hosts get it
  with their next update.
- Dragging the divider between panes, or the sidebar's edge, leaves the
  keyboard in the pane you were typing in.
- After an update, Hyla offers to restart hylad only when the update
  changed it.

## 2.1.4

- The folder picker and the command palette scroll with the mouse wheel
  and trackpad, rather than snapping back to the highlighted row. Thanks
  @ak4duy.

## 2.1.3

- On Windows, turning on **Let other machines connect** in Settings ›
  Hosts no longer flashes a console window open, nor does Hyla on
  another machine connecting to it.
- Settings › Hosts leaves the commands for setting up a host to the guide
  it links to.

## 2.1.2

- Settings › Hosts can share this computer with Hyla on your other
  machines: turn on **Let other machines connect**, and copy the address
  it shows to add it there. hylad then listens on your tailnet, and only
  your Tailscale account may connect. hylad now follows `listen` and
  `listen-allow` in the config file as they change, without a restart,
  and a listener turned off drops the connections it took.
- Hosts can be edited in Settings › Hosts: a host renamed keeps its
  connection and sessions, and one given another address connects again.
  The page links to the guide to setting up hosts.
- On Windows, a restored pane's shell starts under its history, rather
  than drawing what you type at the top of the pane.

## 2.1.1

- On Windows, the mouse wheel scrolls full-screen programs that take the
  mouse as they start, such as pi, rather than stepping through their
  prompt history. Hyla now runs panes in the newer console Windows
  Terminal uses, which it ships, so programs get the mouse, the wheel and
  what they draw as they would there. Windows hosts get it with their
  next update.

## 2.1.0

- Browser panes show web pages beside your terminals: the dev server an
  agent works on, the docs it reads, the pull request it opened. One
  splits, zooms, moves and closes like any pane, and comes back on the
  same page when Hyla restarts. Open one with <kbd>⌘</kbd> <kbd>⇧</kbd>
  <kbd>B</kbd>, by typing an address in the command palette, or with
  `hyla split --url localhost:3000`; <kbd>⌘</kbd> <kbd>L</kbd> goes to
  its address bar, which shows the site's icon.
- `hyla browser` drives a browser pane's page the way `hyla send` and
  `hyla read` drive a terminal: it opens pages, clicks, types, waits for
  elements or text, reads the page's text and HTML, runs JavaScript and
  takes screenshots. Like `hyla do`, it needs Remote Control.
- Browser panes block ads and trackers, with EasyList and EasyPrivacy to
  begin with. Settings › Browser turns it off or picks other filter
  lists, or `browser-block-ads` and `browser-filter-list` in the config
  file, which takes the URL of any list in Adblock Plus syntax too.
- With `focus-follows-mouse`, the pane the pointer moves into gets the
  focus.
- Dim unfocused terminals, in Settings › Terminal, or
  `dim-unfocused-terminals = false`, keeps the terminals you're not in
  from fading.
- The command palette finds commands and Settings pages by keywords, and
  by their English names in any language.
- Hyla shows sessions that run on other machines, such as a Linux dev box,
  a cloud VM or a WSL distribution, in the same sidebar, tagged with each
  host's name, with their statuses and notifications. Add a host in
  Settings › Hosts by the address you'd give ssh, `me@devbox`: Hyla
  reaches it over
  SSH with your keys and agent, or through hylad's listener on your
  tailnet (`listen = tailnet://:7373`), which Tailscale tells who
  connects to. One compressed connection carries all of a host's panes,
  and a host whose link drops shows its sessions faded until Hyla
  reconnects on its own.
- On a host, New Session, Open Project (which lists the host's folders),
  Command-clicking a path (which opens it in the host's `$EDITOR`) and
  pasting an image or files (which copies them to the host) all act on
  the host. Its programs drive the app with `hyla focus` and `hyla do`
  only once you turn on its Remote Control.
- The sidebar stays flat with hosts: their projects follow yours, each
  tagged with its host's name, so the same repository on two machines
  sits side by side. A host has a row of its own only when it needs you,
  as when it can't be reached; one with no sessions doesn't show. Its
  menu is in its projects'. Each host wears a color, picked from its name or set
  with `color=`, on its tag and its name in a pane's header. With hosts,
  Open Project lists any machine's folders in Hyla, with a switch
  between them.
- The server build of Hyla runs hylad and the CLI on Linux, macOS and
  Windows with no app, display or GTK: `curl -fsSL
  https://github.com/egoist/kero/releases/latest/download/install-server.sh
  | sh`, or on Windows `irm .../install-server.ps1 | iex`. The app offers
  to install it on a host that has no Hyla, and to update it to the app's
  version, signed as the app's updates are. Windows hosts are reached
  over OpenSSH, whose shell may be cmd or PowerShell.
- `hyla -H <host>` and `$HYLA_HOST` run commands on a host's sessions; `hyla
  hosts` adds, checks and installs hosts; `hyla clients` lists who is
  connected to hylad; `hyla daemon install-service` runs hylad as a
  systemd user service, a launchd agent or a Task Scheduler task, and
  `hyla daemon serve` in the foreground.
- hylad's socket is its user's from the moment it is made, and hylad
  refuses connections of other users' processes. The login shell is
  looked up through NSS, so LDAP and SSSD accounts get theirs.

## 2.0.11

- The changes panel no longer jumps to the bottom of the list the first
  time a long file's diff scrolls into view, and the header of the file at
  the top of the list stays there as a file is folded, rather than
  vanishing for a moment. Only the diffs in view are built, so a long list
  of changes scrolls as quickly as a short one.
- On Windows 11 24H2 and later, clearing a pane clears the console's screen
  too, so PowerShell's inline predictions no longer draw on the line the
  prompt was on before.

## 2.0.10

- Each pane's title shows the branch it works on and the lines its changes
  add and remove since the last commit, `fix-login +40 −2`, and a merge or
  rebase in progress; click it to open the changes panel. A session on a
  branch other than the repository's default shows that branch in the
  sidebar, and its tooltip how far it is ahead of or behind its upstream
  and how many files changed.
- The changes panel (Option-Command-G, Ctrl+Shift+G on Windows and Linux)
  lists the files a session changed since its agent's last turn, since the
  last commit, or since the branch left the default one, each with its diff
  below it, which follows the file as it changes. Fold a file, resize the
  panel, switch between unified and side-by-side diffs, and in Last Turn
  revert a change or mark it kept.
- `hyla diff` prints a pane's changes as `git diff` does, untracked files
  included; `--turn` and `--branch` choose what to compare against. `hyla
  status --json` and `hyla ls --json` include each pane's branch and
  changes.
- Sessions in a worktree outside its repository join the repository's
  project instead of starting one of their own.
- `git-status = false` stops Hyla running git in your repositories, and
  `diff-layout` keeps the changes panel's diffs unified or side by side.

## 2.0.9

- Only agents that show their work with a progress bar, as Kiro and
  Qwen, turn their pane working by it: Neovim's language-server progress
  no longer marks its pane as working.

## 2.0.8

- Agents no longer rename the session they start in: an unnamed session
  keeps showing its agent's own title, as "Duplicate spinner in pane
  header", not a name in words joined by dashes.
- Files dropped on a pane paste their paths quoted for the program's
  shell, newlines and PowerShell's included.
- Find in a pane highlights a match that wraps in from above the view.
- A pane's scrollback stays whole as it reaches its limit, and a restored
  pane keeps the blank rows at the bottom of its screen.

## 2.0.7

- A split pane's title leads with its program's logo: Claude Code's,
  Codex's and other agents', Node.js's for a script node runs, as vite,
  and those of bun, deno, python, vim, git and docker; a shell's is a
  bolder terminal icon.
- A split pane shows its status once, by its title, not again in the
  chip beside it.
- An unnamed session takes its name from the program in the pane you're
  in, else in the one that most needs you; `session-name` chooses
  between these and the first pane's folder.
- Clear Scrollback in a pane's context menu clears as Cmd+K does, the
  screen too, and works on a full-screen program's.

## 2.0.6

- Images programs show appear in their panes, as grok's preview of a
  pasted image, through the Kitty graphics protocol, as in Ghostty.
- Command-hovering an image's path in a pane previews the image.
- Files dropped on a pane paste their paths, escaped for the shell, as in
  Ghostty: an agent takes a dropped image as a file it attaches.
- The mouse lands where it points in programs that take it in pixels:
  Claude Code's "Jump to bottom" lights up and takes a click, and dragging
  selects its text again.
- Programs asking the terminal's colors get the theme's: Copilot CLI's
  input box is light on a light theme. Colors a program sets for the
  terminal show, and programs that follow the appearance, as Claude Code
  and Copilot CLI, change with it when it goes from light to dark.
- Box drawing and blocks keep their colors under `minimum-contrast`, and
  only rows a program fills extend into a pane's padding, as in Ghostty:
  Copilot CLI's input box and tabs draw as they should.
- A name an agent gave its session with `hyla rename` goes when a new
  conversation starts in the session's first pane.
- After updating, Hyla asks to restart hylad, whose sessions restore as
  after a restart of the Mac.

## 2.0.5

- Find in a pane's scrollback with Cmd+F (Ctrl+F on Windows).
- Text stays readable on a light background: colors meant for a dark one,
  as Claude Code's near-white grays, get enough contrast with it. The new
  `minimum-contrast` setting sets how much, as in Ghostty.
- Command-hovering a link in a terminal underlines it.
- A pane shows where its agent works: the worktree Claude Code went into,
  rather than the folder its shell started in. Links, Copy Directory and
  Reveal follow it.
- Codex sessions are told to the pane that runs them, for resuming after
  hylad restarts, rather than to the pane that first started Codex's
  background service.

## 2.0.4

- Terminals show the cursor chosen in Settings, its shape and whether it
  blinks, rather than always a blinking block.

## 2.0.3

- An agent sitting at its prompt no longer shows as needing you, as Claude
  Code did a while after answering. A bell or a program's desktop
  notification leaves its status alone; programs' notifications show as
  they are.

## 2.0.2

- Installing the command line tool on macOS asks for an administrator's
  password instead of failing.

## 2.0.1

- Hyla speaks Simplified Chinese; pick the language in Settings.
- Rename a project from its menu in the sidebar.
- `hyla skill setup` hooks Claude Code, Codex, Pi and OpenCode into Hyla as
  they start: an agent learns its session and pane, names an unnamed session
  after its task, and resumes when hylad restarts.
- `hyla new|split --wait` and `hyla wait --exit` exit with the command's
  status.
- When hylad runs another version of Hyla, a Restart Service chip offers to
  restart it. Settings shows updates on its General page.
- A home directory pane shows `~` once in its header.

## 2.0.0

Hyla, rewritten from the ground up: sessions grouped by project in a sidebar
that shows which are working, which need you and which are done. Sessions run
in hylad, a daemon of their own, so quitting Hyla leaves them running.

- Runs on macOS, Windows and Linux.
- The `hyla` CLI drives sessions from a shell or an agent.
- Updates itself from Hyla's releases.
