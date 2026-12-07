# Contracts — Data stability & rollback

- `GET /api/analysis/{id}/sdd`: analysis feature manifest. Requires authenticated workspace access.
- `GET /api/analysis/{id}/sdd/download`: complete ZIP with `.specify/` and `specs/` directories; authenticated.
- `GET /api/studio/v2/jobs/{id}/sdd`: development feature manifest; requires job visibility.
- `GET /api/studio/v2/jobs/{id}/sdd/download`: complete ZIP; requires job visibility.
- The above endpoints do not accept SQL or mutate SQLite.
- A service contract remains authoritative from its source Swagger version, never inferred from generated UI code.


## Adoption audit — 2026-11-19

Requirements and acceptance are in spec.md; exact requirement/task/code/test references are in traceability.json. Original construction was not established as fully spec-first. Runtime consistency corrections are feature 012. Local regression is recorded in 012/evidence; browser/native/live acceptance must not be inferred from Go tests. No database schema change is introduced by this audit.

Authority: existing authenticated handlers in the code paths listed by traceability.json. SDD route/failure and manifest contracts are defined concretely in specs/012-sdd-revision-integrity/contracts/contract.md; user-visible Swagger payloads preserve technical source types.
