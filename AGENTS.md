# Hyla

- Cutting a release: follow [RELEASING.md](RELEASING.md), from `master`.
- The app's code is `internal/app/window`; `package main` is
  `cmd/hyla/main.go`, which sets the window's hooks and nothing else.
- A tag push publishes its release when every job of the Release run
  passed: tag only when the user asks to release, and never publish a
  draft by hand. A job that failed leaves the draft unpublished.

## The branches

This repository is `smallnest/hyla`, which was the fork `smallnest/kero` of
`egoist/kero` and is a project of its own now.

- `master` is where Hyla lives: build, test and tag releases from it,
  and commit features to it: no feature branches, no merges of them.
- `main` and `dev` are the fork's branches, from before the rename: the
  history `master` comes from. Do not branch from them, and do not
  release them.
- `backup/pre-rebase-main` is a backup only.

### Update from upstream

```sh
git checkout master
git fetch upstream
git merge upstream/main
go build ./... && go vet ./... && go test ./internal/...
git push origin master
```

Resolve conflicts on `master`, keeping both sides: the fork's features
(below) must survive a merge.

### Add a feature

```sh
git checkout master
# ... commit, on master ...
```

### Take one upstream commit

```sh
git fetch upstream
git checkout master
git cherry-pick -x <sha>
```

Keep `-x`, so the commit names where it came from.

## The fork's features keep working

Each fork feature came as a pull request upstream never merged, and it
lives in `master`, not only in its branch. Merging upstream, or any branch,
must keep every one: resolve a conflict by keeping both sides, never by
taking upstream's file whole, and check them after the merge rather than
only that it builds.

| Feature | PR | Code to find | Tests |
|---|---|---|---|
| Files view in the side panel | #241 | `sideFiles`, `filesRoot` | `TestFilesTab`, `TestFilesIconsAndMenu`, `TestViewerImageAndOpen` |
| Sidebar sort and group, project badges, folded projects | #214 | `sortButton`, `sessionSidebar`, `BadgeColor`, `projectInitial`, `dateHeader` | `TestProjectOrder`, `TestProjectDrag`, `TestSessionAlign`, `TestCollapseSelectedProject`, `TestSidebarRowKeepsTime` |
| Background opacity and blur | #211 | `washOpacity`, `vibrancyFor`, `WindowBlur` | `TestVibrancyFor`, `TestBlurlessBackgroundIsTranslucent`, `TestTranslucentGlass` |
| The menu of installed monospaced fonts | #209 | `fontOptions` | `TestFontOptionsInstalled` |
| Hyla the frog | #206 | `pet.go`, `petme.State` | `go test ./internal/app/window -run TestPet` |
| Quitting ends this machine's sessions | #219 | `quitRequested`, `quitAndEnd`, `QuitEndsSessions` | `TestQuitEndsSessions` |

```sh
for s in sideFiles filesRoot sortButton sessionSidebar BadgeColor fontOptions petme.State quitRequested vibrancyFor; do
	grep -rq "$s" --include='*.go' . || echo "missing: $s"
done
go test ./internal/app/window -run 'TestFilesTab|TestFilesIconsAndMenu|TestViewerImageAndOpen|TestProjectOrder|TestProjectDrag|TestSessionAlign|TestCollapseSelectedProject|TestSidebarRowKeepsTime|TestQuitEndsSessions|TestFontOptionsInstalled|TestVibrancyFor|TestBlurlessBackgroundIsTranslucent|TestTranslucentGlass'
```

The branches the pull requests came from (`feat/files-view`,
`sidebar-sort`, `window-opacity`, `font-picker`, `hyla-pet`,
`quit-ends-sessions`) are behind `master` and may be rebased: a commit that
looks missing there says nothing about `master`. Check the code and the
tests above.

Two merges showed why. One took upstream's `view.go` whole: 2.1.21 lost
the sidebar's sort button, its colored badges and its indentation, while
the data side stayed, and nothing failed to build or test. The other left
`files.toggle` with a "this fork has no Files view" case: the menu entry
named Toggle Side Panel opened Changes. Neither shows in the app's
strings either, since a locale file keeps the words of a view that no
code opens, and a feature's test can go missing with its code.

## Which repository releases come from

Hyla here releases as `smallnest/hyla`: `mygo.json` `updates.github`,
`internal/update.Repo`, and the install scripts in `scripts/` name it.
Do not change them back to `egoist/kero`. The old releases app updates
from `egoist/kero`; new builds update from `smallnest/hyla`.

`smallnest/kero` holds what Hyla was called up to 2.1.37. Nothing is
published there any more: a 2.x app does not update itself to Hyla, and
the README tells its user to install Hyla once.

## The rename from Kero

The app, the command, the daemon (`kerod`), the server build, the
directory it keeps settings in and the `KERO_*` variables Hyla exports
were Kero's. Hyla reads none of it now: its directory, its configuration
file and its variables are its own, and a Kero on the same machine keeps
its own where they are. Do not add a migration back, and do not remove a
Kero's files, links, services or hooks.

The one thing that stays is the website and the docs at `kero.sh`,
because the domain is Hyla's for now: a doc link to `kero.sh` is not a
leftover.

## Signing and the update key

There is no Apple Developer ID. macOS builds are ad-hoc signed (an
`xattr -d com.apple.quarantine` for a user who downloads one), and no
release takes a certificate or notarization.

`~/.hyla-release-keys/mygo-update.key` signs updates; its public half is
`mygo.json`'s `updates.publicKey`, which `internal/update.PublicKey` holds
too. Never commit the secret, and never replace the pair: every installed
app trusts only that public key.

3.0.0 was an exception: the pair of 2.x was lost, so it starts a new one.
No release is stranded by it, because a 2.x app does not update from this
repository anyway. From here on the pair stays as it is.

## Engineering guardrails and decomposition rules

### Guardrails (machine-enforced)

- **Single-source layering**: `internal/arch/arch.go` (`base -> wire -> engine -> daemon -> ui -> cli`) owns `layerNames`. Register every new package there (`TestListed`), and keep `internal/proto` free of `mygo` and Feishu SDK imports (`TestProtoNoHeavyDeps`).
- **Pure rendering & serialized UI loop**: view construction must never dial hosts or attach terminals (`TestRenderDoesNotAttachTerminals`). Production callbacks serialize through `mainLoop` (`internal/app/window/events.go`, falling back to `mygo.RunOnMain` when no window is open); headless tests use the serial event pump (`testApp`).
- **Compile-time checks over runtime reflection**: avoid reflection in production state checks (e.g. `modals.Stack.AnyOpen` uses explicit typed checks paired with a `NumField` exhaustiveness test in `stack_test.go`).
- **Non-window `-race` by default**: both `./scripts/prepush-check.sh` and `.github/workflows/ci.yml` run `go test -race` across every non-window package under `./internal/...` plus `go test -race -short ./internal/app/window` (software-rasterized UI tests opt out via `newUITester`/`newUITesterWith`; every logic, concurrency, and newly added test runs under `-race` by default with no allowlist).

### Decomposition rules

- **Extract by state ownership**: new domain state goes into its own package alongside the methods that mutate it (e.g. `internal/app/hosts`, `prefs`, `terms`, `internal/plugins/runtime`, `internal/ui/modals`), rather than adding fields directly to `window.App`. External callers should use owner methods (`DropAll`, `DropWhere`) rather than ranging over raw maps.
- **Inject collaborators instead of mirror interfaces**: when layering allows direct dependency on a domain owner (e.g. `*pluginrt.Runtime`, `*pluginview.View`), pass it into `New(...)` directly instead of wrapping its methods into a 20+ method `Host` interface and pass-through adapter.
- **Single implementation for platform FFI & shared helpers**: consolidate duplicated OS bindings (`internal/sck`) and shared parsers (`pluginview.ParseTabID`) in one package; do not copy-paste across packages.
- **Split 1,000+ line files by domain with 100% parity**: decompose monoliths into focused ~150–500 line files in the same package (like `internal/daemon/rpc*.go`), verifying exact behavior/case parity and zero wire-protocol drift.
- **Test extracted packages directly & commit in small units**: every extracted package must carry its own `-race`-clean unit tests using a narrow fake `Host`; ship refactors in small, reviewable commits (typically 4–15 files) and keep `plans/architecture.md` factual (current state + remaining debt only).

## Checks before a push

The app's tests are `./internal/app/window`'s: the root is `cmd/hyla`, with
none. Run the mandatory pre-push gate before every `git push origin master`:

```sh
./scripts/prepush-check.sh
bun install && bun run --filter website build   # when the website changes
```

Before pushing:
- Review `git diff --stat origin/master..HEAD` (printed by `./scripts/prepush-check.sh`) and inspect high-risk diffs (mutexes/concurrency, FFI/`unsafe`, and `internal/proto` wire changes) rather than pushing blind.
- Before pushing a merge, ensure the fork feature symbol check and tests inside `./scripts/prepush-check.sh` pass cleanly.

After pushing to `origin/master`:
- Wait for GitHub Actions `CI` (`gh run watch` or `gh run list`) to pass green before considering work done or cutting any release.

`bun install` rewrites `bun.lock`. Restore it unless the dependencies
really changed.
