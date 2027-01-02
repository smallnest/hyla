#!/bin/sh
# Render the fixtures used by the v0.11.1 macOS/arm64 baseline. Other font
# installations or platforms may produce differences worth inspecting.
set -eu
cd -P "$(dirname "$0")/.."
if [ ! -d internal/buildinfo/_hyladSource ]; then
    sh scripts/sync-buildinfo.sh
fi
base=internal/app/window/testdata/baseline
shots=$(mktemp -d "${TMPDIR:-/tmp}/hyla-window.XXXXXXXX")
echo "Rendering window fixtures in $shots"
HYLA_SHOTS="$shots" CGO_ENABLED=0 go test -count=1 ./internal/app/window \
    -run '^Test(NestedSplitKeys|FilesTab|SettingsSearch|BrowserPane|FindBar|QuickPanelPanes)$'
if ! diff -qr "$base" "$shots"; then
    echo "Compare $shots with $base before accepting any changes." >&2
    exit 1
fi
rm -r "$shots"
echo 'All window snapshots match.'
