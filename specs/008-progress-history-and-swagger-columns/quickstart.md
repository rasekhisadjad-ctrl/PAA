# Quickstart

Open an active and a completed job. Inspect both reports. Open a Swagger diff and compare its browser and exported HTML layouts.


## Adoption audit — 2026-11-19

Requirements and acceptance are in spec.md; exact requirement/task/code/test references are in traceability.json. Original construction was not established as fully spec-first. Runtime consistency corrections are feature 012. Local regression is recorded in 012/evidence; browser/native/live acceptance must not be inferred from Go tests. No database schema change is introduced by this audit.

Run `python3 scripts/validate_sdd.py` from the application root, then `go test ./...` in source. Exercise the listed workspace/fixture behavior before accepting a deployment.
