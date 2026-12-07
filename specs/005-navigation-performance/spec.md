# Feature Specification — 005-navigation-performance (adoption audit)

**Status**: Existing implementation, audited 2026-11-19; live acceptance remains separate.
**History**: original spec preserved in baseline-original-spec.md. This is retrospective adoption, not a fabricated original spec-first chronology. Runtime corrections are governed by 012.

## Clarifications
Existing product behavior is preserved; no extra functionality or real-world acceptance is inferred from these tests. Browser-specific behavior requires browser checks in addition to Go fixtures. PAA tooling architecture must not be confused with generated target-system architecture.

## Functional Requirements
- **FR-001**: خواندن داشبورد و گزارش‌گیری نباید تاریخچهٔ حجیم Swagger را بی‌دلیل کپی کند.
- **FR-002**: نشست بیکار، جابه‌جایی فضا و بازگشایی SQLite نباید داده را از دست بدهد.
- **FR-003**: منوی Swagger تیم و اکشن نوتیف باید در UI کنار هم/پایدار باشند.

## User Scenarios & Testing
### US1 — requirement FR-001 (P1)
Given an authorized existing workspace and relevant source fixture, when the behavior defined in FR-001 is exercised, then the stated output/data-continuity constraint must hold. Independent verification: `TestDashboardSnapshotDoesNotCloneSwaggerHistory, TestSQLiteReportingFingerprintTracksOnlyProjectionChanges`; inspect UI separately where the requirement is visual.

### US2 — requirement FR-002 (P1)
Given an authorized existing workspace and relevant source fixture, when the behavior defined in FR-002 is exercised, then the stated output/data-continuity constraint must hold. Independent verification: `TestV192SessionSurvivesIdleAndOldExpiryUntilManualLogout, TestSQLiteReopensCachedSwaggerHistory`; inspect UI separately where the requirement is visual.

### US3 — requirement FR-003 (P1)
Given an authorized existing workspace and relevant source fixture, when the behavior defined in FR-003 is exercised, then the stated output/data-continuity constraint must hold. Independent verification: `TestV197TransportTimeoutAndSwaggerAutoStillPresent`; inspect UI separately where the requirement is visual.

## Edge Cases
Missing source, empty model, unauthorized workspace, interrupted analysis and failed write are explicit failures/review conditions; generation never implies production build or external approval. Old artifacts remain readable and customer data must not be bundled.

## Success Criteria
SC-001: mapped regression tests pass without destructive migration. SC-002: each FR maps to an implementation file and existing test. SC-003: native deployment, browser-only acceptance and live identity remain separately reported where not exercised locally.

## Key Entities
AnalysisRun, ReviewDecision, SwaggerVersion, workspace session, managed artifact revision; concrete fields remain defined by the source contracts, not duplicated guesses.
