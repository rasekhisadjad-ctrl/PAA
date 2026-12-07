# Quickstart — Data stability & rollback

1. Read `.specify/memory/constitution.md` and `spec.md`.
2. Examine the implementation files referenced in `plan.md`.
3. Run `python scripts/validate_sdd.py`.
4. Run `cd source && go test ./... && go vet ./...`.
5. Build Windows x64 release and verify rollout with a copy of existing data.
6. Review unchecked tasks in `tasks.md` and report runtime gaps without disguising them as converged.


## Adoption audit — 2026-11-19

Requirements and acceptance are in spec.md; exact requirement/task/code/test references are in traceability.json. Original construction was not established as fully spec-first. Runtime consistency corrections are feature 012. Local regression is recorded in 012/evidence; browser/native/live acceptance must not be inferred from Go tests. No database schema change is introduced by this audit.

Run `python3 scripts/validate_sdd.py` from the application root, then `go test ./...` in source. Exercise the listed workspace/fixture behavior before accepting a deployment.
