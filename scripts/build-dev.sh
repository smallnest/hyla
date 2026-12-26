#!/bin/sh
# Build a local desktop executable. Keep dependency optimizations and the
# normal Go build cache, but spend less time compiling frequently edited code.
set -eu
cd "$(dirname "$0")/.."

./scripts/sync-buildinfo.sh
mkdir -p build/dev
exec go build -buildvcs=false -ldflags='-s -w' \
    -gcflags='hyla/internal/app/window=-N -l' \
    -gcflags='hyla/internal/cli=-N -l' \
    -gcflags='hyla/internal/daemon=-N -l' \
    -o build/dev/ ./cmd/hyla
