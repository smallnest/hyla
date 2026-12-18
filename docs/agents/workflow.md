# Workflow

- **Tracker:** GitHub (`smallnest/hyla`)
- **Default branch:** `master`
- **Issue range syntax:** `#N` or `#N ~#M` (inclusive)
- **Verification:** `./scripts/prepush-check.sh` before every push; skip the
  website build unless `website/` or `docs/` changed.
- **Spec and design docs:** `plans/architecture.md` (current package layers
  and state ownership), `plans/invariants.md` (property tests and formal
  checks), `docs/implicit-state-machines.md` (historical audit).

Implementation commits reference the issue number (`#N`). After a push, wait
for the `CI` workflow to pass before considering an issue done.

## Gotchas

- CLI commands that pass user-supplied local file paths to hylad must
  resolve them with `filepath.Abs` before the RPC: a daemon started by
  launchd, systemd or Task Scheduler does not run in the user's shell
  directory.
- Edit `locales/*.json` with a JSON-aware tool rather than text surgery,
  then run `go tool mygo generate`.
