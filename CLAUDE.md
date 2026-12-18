# Hyla

- Cutting a release: follow [RELEASING.md](RELEASING.md).

- Editing `locales/*.json`: rewrite with a JSON-aware tool, not text surgery, then run `go tool mygo generate`; `go tool mygo i18n check` must pass.
- CLI commands that hand local file paths to `hylad` must resolve them with `filepath.Abs` first: a service-managed daemon's working directory is not the user's shell directory.

## Rules and enforcement

| Rule | Enforced by |
|------|-------------|
| Packages import only their layer or lower | `go test ./internal/arch` in `scripts/prepush-check.sh` |
| All tests compile on darwin, linux and windows | `GOOS=linux/windows go vet ./...` in `scripts/prepush-check.sh` |
| Locale catalogs are valid and share the same keys | `go tool mygo i18n check` in `scripts/prepush-check.sh` |
| Views build without side effects, including no data refresh in a render frame | `TestRenderDoesNotAttachTerminals`, review (`plans/architecture.md`) |
| Daemon broadcast events that touch local files, prefs or plugins run only for the local host in `EventOf` | review (`plans/architecture.md`) |
| CLI resolves local file paths to absolute paths before RPC | review (`docs/agents/workflow.md`) |
