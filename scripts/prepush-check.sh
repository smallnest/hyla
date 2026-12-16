#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "==> [1/9] Regenerating embedded hylad buildinfo"
go generate ./internal/buildinfo
if [[ -n "$(git status --porcelain internal/buildinfo)" ]]; then
	echo "error: tracked files in internal/buildinfo changed after go generate; stage and commit them before pushing"
	git status --short internal/buildinfo
	exit 1
fi

echo "==> [2/9] Building all packages (darwin + linux + windows cross-checks)"
go build ./...
GOOS=linux go build ./cmd/hyla-server ./internal/proto ./internal/sck
GOOS=windows go build ./internal/proto ./internal/sck

echo "==> [3/9] Running go vet"
go vet ./...

echo "==> [4/9] Checking architecture layers and dependency boundaries"
go test -v ./internal/arch

echo "==> [5/9] Running -race tests on concurrent subsystems"
go test -race ./internal/daemon ./internal/sck ./internal/winrec ./internal/remotedesktop ./internal/app/terms ./internal/plugins/runtime
go test -race -run 'TestEventPump|TestPluginPaletteRaceFree|TestWheelClaimsWhenRest|TestHasModalOpenAndSidebarTakesFilesExclusivity|TestFeishuSettingsChangedGate|TestFeishuRestartNotCalledOnUnrelatedApply|TestChat|TestAddK8s|TestSidebarK8s|TestAddSSH|TestSidebarSSH|TestViewerImageAndOpen|TestInfoCardUnwrap|TestWatchTerm|TestPluginSettingsPageLifecycleEventsAndFallback|TestRemoteHostSidebarStatusAndMenu|TestAdsCompileAgainAfterAFailure|TestAdsWaitAfterAFailure' ./internal/app/window

echo "==> [6/9] Running full ./internal/... test suite"
go test ./internal/...

echo "==> [7/9] Checking i18n message catalogs"
go tool mygo i18n check

echo "==> [8/9] Verifying fork feature symbols and tests"
for s in sideFiles filesRoot sortButton sessionSidebar BadgeColor fontOptions petme.State quitRequested vibrancyFor; do
	if ! grep -rq "$s" --include='*.go' .; then
		echo "missing fork feature symbol: $s"
		exit 1
	fi
done
go test ./internal/app/window -run 'TestFilesTab|TestFilesIconsAndMenu|TestViewerImageAndOpen|TestProjectOrder|TestProjectDrag|TestSessionAlign|TestCollapseSelectedProject|TestSidebarRowKeepsTime|TestQuitEndsSessions|TestFontOptionsInstalled|TestVibrancyFor|TestBlurlessBackgroundIsTranslucent|TestTranslucentGlass'

echo "==> [9/9] Diff summary against origin/master"
if git rev-parse --verify origin/master >/dev/null 2>&1; then
	git diff --stat origin/master..HEAD
else
	git diff --stat HEAD~1..HEAD
fi

echo "prepush-check: ALL CHECKS PASSED"
