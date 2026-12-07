# Contract
Swagger change offset and limit apply after filtering. Download formats use the same exact operation and change-kind filters. Invalid Aggregate approval returns a conflict without mutating the candidate.


## Adoption audit — 2026-11-19

Requirements and acceptance are in spec.md; exact requirement/task/code/test references are in traceability.json. Original construction was not established as fully spec-first. Runtime consistency corrections are feature 012. Local regression is recorded in 012/evidence; browser/native/live acceptance must not be inferred from Go tests. No database schema change is introduced by this audit.

Authority: existing authenticated handlers in the code paths listed by traceability.json. SDD route/failure and manifest contracts are defined concretely in specs/012-sdd-revision-integrity/contracts/contract.md; user-visible Swagger payloads preserve technical source types.
