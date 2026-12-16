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
