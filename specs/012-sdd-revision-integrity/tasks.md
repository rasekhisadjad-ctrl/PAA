# Tasks — 012-sdd-revision-integrity

## Phase 1 — Setup
- [x] T001 Pin official workflow, record baseline audit and active feature in docs/reference/spec-kit-upstream and .specify/feature.json. [FR-008]
- [x] T002 Complete 011 requirements and API/tool inventory contracts in specs/011-codex-workspace. [FR-008]
## Phase 2 — Foundation
- [x] T003 Add regression tests before code in source/sdd_revision_v110_test.go. [FR-001, FR-002, FR-003, FR-004, FR-006]
- [x] T004 Implement fingerprint, safe bundle validation, field contracts and trace hooks in source/sdd_revision_v110.go and source/sdd_runtime_v110.go. [FR-002, FR-003, FR-005]
## Phase 3 — US1 / analysis publish
- [x] T005 [US1] Stage SDD with candidate and rollback in source/assistant_tools.go. [FR-001]
- [x] T006 [US2] Read current directory and rebuild stale/invalid bundle under authorized endpoint in source/sdd_runtime_v110.go. [FR-002, FR-003, FR-004]
## Phase 4 — US3 / development
- [x] T007 [US3] Refresh source hashes, invalidate unexecuted gates and block internal edits in source/studio_next.go and source/sdd_revision_v110.go. [FR-006]
## Phase 5 — US4 / governance and delivery
- [x] T008 [US4] Validate exact FR/task/code/test coverage and dynamic prerequisites in scripts/validate_sdd.py and .specify/scripts/. [FR-008, FR-010]
- [x] T009 [US4] Run full tests, targeted race, vet, cross build and inspect latency/lock triggers; write evidence/. [FR-007, FR-009, FR-010]
- [x] T010 [US4] Converge local findings, record external gates and package unchanged normal plus corrected SpecKit with hashes. [FR-008, FR-009]

Dependencies: T001→T002→T003→T004→T005/T006/T007→T008→T009→T010. No task is marked parallel because shared publication paths require sequential review. Target-monorepo build and live external authentication are separate unexecuted acceptance gates, not tasks claimed complete here.
