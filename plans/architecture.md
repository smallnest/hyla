# Architecture

Status: current as of 2026-12-16. This file describes the tree as it is,
not a future plan. Historical migration notes were removed so the document
cannot claim packages or steps that do not exist.

## Layers

`internal/arch/arch.go` owns one authoritative map, `layerNames`, from
package import path to layer. `Layers` orders the layers bottom-up:

```
base -> wire -> engine -> daemon -> ui -> cli
```

A package may import any package of its own layer or a lower layer; it may
not import a higher layer or the root `hyla` package. `internal/arch` checks
this for `darwin`, `linux` and `windows` using `go list`.

New packages must be added to `layerNames`; `TestListed` fails until they
are. There are no per-layer allowlists to keep in sync.

## State ownership

`internal/app/window.App` is the main-thread coordinator. Domain state with
its own packages:

- `internal/app/hosts` owns `Set`: the machines, their merged protocol state,
  ownership by host, lookup and `MergeState`.
- `internal/app/prefs` owns `Prefs`, its JSON file, defaults and validation,
  plus the persisted `Remote`, `SSHHost` and `K8sPod` records.
- `internal/app/terms` owns `Entry`, the `Registry` of attached terminals,
  and `Manager`: the LRU of attached panes, the attach/reattach/watch
  lifecycle, wheel-rest claims and terminal options built from settings.
- `internal/plugins/runtime` owns the plugin runtime: the UI-host
  coordinator lifecycle, theme and locale snapshots, daemon status cache,
  plugin reload wiring, preseeded snapshots and daemon-caller addressing.
- `internal/ui/modals` owns the modal `Stack` and the single answer to
  "does a modal own the window".
- `internal/agents` owns the built-in/plugin agent registry and fork rules.
- `internal/paths` and `internal/appdir` own path helpers and application
  directories/sockets; `internal/proto` is wire protocol and model types
  only (no UI framework, SDK, or file-system identity helpers).
- `internal/labels` owns pure title, directory-name and relative-time text
  helpers shared by protocol, daemon and views.

The remaining `window` files are view adapters, lifecycle and feature glue.
Moving more state means moving methods with it; new state should not be
added directly to `App`.

## Event loop and rendering

Production callbacks run through `mainLoop` (`internal/app/window/events.go`).
`RunLater` posts to the same main loop as background completions. Deferred
handlers capture stable IDs and look up current panes when they run.
Headless tests advance the queue with `drainPump` or `waitPump` even when
neither window renders a frame.

`windowLoop.Changed` routes session, selection, terminal and settings changes
to the windows that display them. The terminal manager reports attachment,
success, failure and removal on the main loop. Settings that require new
terminals schedule a check of the visible panes after the handler returns.

`internal/app/sync` checks for a launch sync on the first daemon snapshot.
Local edits reset a 30-second timer. Its callback posts to the main loop and
checks the latest deadline. An edit that comes due during a sync runs when
that sync completes. Application quit stops the timer and cancels the job.

View construction must be free of side effects such as dialing hosts or
creating terminals. Terminals are attached when a session becomes visible
(`TakeStateOf`, `selectSession`, quick terminal show/session switch) and on
explicit focus/retry actions. Rendering only reads that state. A regression
test (`TestRenderDoesNotAttachTerminals`) fails if a frame creates a
terminal. Pages that read data from the daemon (as Settings › Profiles
does) refresh on page open or a navigation click, never while building a
frame, and a failed refresh clears the loaded flag so the next open retries.

A daemon broadcasts to every subscribed client, remote hosts included.
`EventOf` must decide whether a new event's work belongs to the local
machine (`h == a.Local()`): settings, prefs, plugin files and profile state
are local-only, while a remote host's session events only update its
merged state.

## Verification

- `go test ./internal/arch` enforces layers.
- `go test ./internal/proto` and `TestProtoNoHeavyDeps` keep the wire package
  off `mygo` and the Feishu SDK.
- `TestRenderDoesNotAttachTerminals` guards side-effect-free rendering.
- `TestTerminalReconnectWithoutFrames` exercises a terminal against a local
  test daemon through disconnect, reconnect and a settings change.
- `./scripts/check-window-baseline.sh` renders nine fixtures and compares them
  with `internal/app/window/testdata/baseline` (MyGo v0.11.1, macOS arm64).
  The script keeps differing images for inspection. Fonts and platforms can
  affect the result, so this check runs separately from CI.
- `TestHasModalOpenCoversEveryDialog` verifies `modals.Stack.AnyOpen` stays
  exhaustive over all fields of `modals.Stack` without runtime reflection.
- `.github/workflows/ci.yml` and `scripts/prepush-check.sh` run build, vet,
  architecture checks, `-race` across all non-window `internal/...` packages plus
  `go test -race -short ./internal/app/window` (software-rasterized UI tests opt
  out via `newUITester`/`newUITesterWith`), and the full `./internal/...` suite.

## Known remaining debt

These are tracked here because they are still true; they are not hidden in a
"done" bullet:

- `internal/app/window/plugins.go` still carries the app-side plugin action
  dispatch and the daemon host bridge (`appPluginBridge`); those translate
  between plugin requests and window actions/sessions, so they stay in the
  composition layer. Plugin rendering lives in `internal/ui/pluginview` (with
  `*pluginrt.Runtime` injected directly and shared `ParseTabID`), Settings ›
  Plugins in `internal/ui/pluginsettings` (taking `*pluginrt.Runtime` and
  `*pluginview.View`), and the runtime lifecycle in `internal/plugins/runtime`.
- `internal/daemon/rpc.go` is now split into domain RPC handler files
  (`rpc_pane.go`, `rpc_orchestration.go`, `rpc_project_fs.go`,
  `rpc_integrations.go`), `internal/daemon/session.go` into `session.go`,
  `pane_detect.go`, and `pane_stream.go`, and `internal/ui/settings/window.go`
  into `window.go`, `pages_general.go`, `pages_terminal.go`, and
  `pages_system.go`. Remaining large files/packages (`internal/daemon/daemon.go`,
  `internal/feishu/`) still need similar domain decomposition.
- `internal/app/window/config_apply.go` and `session_actions.go` are the
  remaining cross-cutting coordinators: applying settings fans out to
  terminals, windows, plugins, pet and daemon; session actions mutate the
  synced protocol state and call hosts. They own no independent state that
  is not already in `hosts`, `prefs` or `terms`, so they remain in `window`
  until a real command boundary is introduced.
- `App` still has thin view adapters for the view interfaces (`internal/ui/sidebarview`,
  `internal/ui/panes`, `internal/ui/settings`); shrinking those remaining
  pre-existing view interfaces is tracked incrementally.
