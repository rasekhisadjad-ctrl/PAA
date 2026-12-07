# Pre-implementation consistency analysis — 2026-11-19

Read-only assessment of spec/plan/tasks after clarification and before production edits.

| Finding | Severity | Requirement | Resolution in owning artifact |
|---|---|---|---|
| Existing SDD can be stale after chat | CRITICAL | FR-001/002 | US1, T005/T006, atomic publication plan |
| Old manifest self-hash | HIGH | FR-003 | exact file-map invariant, T004 |
| Dev edit invalidates source hash | HIGH | FR-006 | US3, T007 |
| Presence-only validator | HIGH | FR-010 | trace graph validator T008 |
| Historical lifecycle cannot be re-created | MEDIUM | FR-008 | retrospective audit noted; fresh lifecycle 012 |
| External Windows/AI/OAuth not runnable locally | MEDIUM | SC-005 | external gate explicitly excluded from local PASS |

All FR-001–010 have tasks; US1–US4 have acceptance examples. No incompatible architecture/schema change planned. No remaining product ambiguity blocks implementation. These findings describe baseline defects to be verified after tasks; they do not claim remediation before code exists.
