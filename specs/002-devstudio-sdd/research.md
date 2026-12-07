# Research

- Official reference: https://github.com/github/spec-kit (checked on 2026-11-03).
- Official workflow: constitution → specify → clarify → plan → checklist → tasks → analyze → implement → converge.
- Existing code: PAA 1.9.1 Go backend + SQLite and management of files on disk.
- Decision: Dev Studio must consume the same spec before code-generation, include current source contracts in AI refinement, validate generated file hashes and publish remaining build/human-review gates.
- Rejected alternative: A documentation-only rename of existing reports to `spec.md` without evidence and quality gates.


## Adoption audit — 2026-11-19

Requirements and acceptance are in spec.md; exact requirement/task/code/test references are in traceability.json. Original construction was not established as fully spec-first. Runtime consistency corrections are feature 012. Local regression is recorded in 012/evidence; browser/native/live acceptance must not be inferred from Go tests. No database schema change is introduced by this audit.
