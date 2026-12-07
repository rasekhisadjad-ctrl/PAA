# Data Model

The current SQLite schema remains unchanged. No added persistent tables or changes to account/session/AI token records.

- `AnalysisRun` retains existing IDs, provenance and output dir plus optional backward-compatible `sddStatus` JSON field.
- `SDDManifest` is a JSON file with feature, phase, status, checksums and version metadata.
- `DSJob` owns a separate managed SDD bundle; no new external storage server is introduced.
- `Traceability` maps IDs to current source Swagger version, API Doc and analyses.


## Adoption audit — 2026-11-19

Requirements and acceptance are in spec.md; exact requirement/task/code/test references are in traceability.json. Original construction was not established as fully spec-first. Runtime consistency corrections are feature 012. Local regression is recorded in 012/evidence; browser/native/live acceptance must not be inferred from Go tests. No database schema change is introduced by this audit.
