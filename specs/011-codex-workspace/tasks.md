# Tasks — audited implementation baseline

These map existing code; checked means local implementation inspected, not live service acceptance. Original historical task table is preserved separately.

- [x] T001 [US1] Audit `source/web/assistant.js` and `TestAssistantUnrelatedRequests`. [FR-001]
- [x] T002 [US2] Audit `source/assistant_store.go` and `TestAssistantIsolationPersistenceAndQueryBudget`. [FR-002]
- [x] T003 [US3] Audit `source/assistant_runtime.go` and `TestAssistantTurnToolsPersistenceAndIdempotency`. [FR-003]
- [x] T004 [US4] Audit `source/assistant_http.go` and `TestAssistantTurnToolsPersistenceAndIdempotency`. [FR-004]
- [x] T005 [US4] Audit `source/assistant_tools.go` and `TestAssistantEditConflictAndArtifacts`. [FR-005]
- [x] T006 [US4] Audit `source/database_console_v180.go` and `TestAssistantSQLExecutionBudgetAndBackup`. [FR-006]
- [x] T007 [US4] Audit `source/assistant_http.go` and `TestAssistantUnrelatedRequests`. [FR-007]
- [x] T008 [US4] Audit `source/assistant_http.go` and `TestAssistantTurnToolsPersistenceAndIdempotency`. [FR-008]
- [x] T009 [US4] Audit `source/assistant_runtime.go` and `TestAssistantTurnToolsPersistenceAndIdempotency`. [FR-009]
- [x] T010 [US4] Audit `source/assistant_store.go` and `TestAssistantPersistedProposalHTTP`. [FR-010]

External acceptance: real ChatGPT inference, GitHub/Figma OAuth permissions, Windows keyring and sandbox remain pending; they cannot be closed by this retrospective mapping.
