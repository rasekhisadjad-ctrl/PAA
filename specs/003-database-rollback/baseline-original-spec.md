# Feature Specification: Data stability & rollback

**Feature Branch**: `003-database-rollback`  
**Status**: Implemented in source / external acceptance pending  
**Input**: PAA v1.9.1 baseline + requested full SDD integration

## User Scenarios & Testing
### User Story 1 — Data stability & rollback (Priority: P1)

**Independent Test**: Inspect generated SDD assets, compare traceable source contract references with the source AnalysisRun and execute Go regression tests.

**Acceptance Scenarios**:
1. **Given** a source-backed analysis and current Swagger, **When** the pipeline runs, **Then** standard feature artifacts are generated and review limitations are visible.
2. **Given** an existing SQLite and documented source files, **When** v1.10.0 starts, **Then** no destructive schema migration or manual data copy is required.
3. **Given** a team or personal workspace, **When** the API is called from an unauthorized workspace, **Then** the artifacts are not disclosed.

### Edge Cases
- Unresolved conflicts, interrupted AI, empty Swagger, missing contract or failed artifact writes cannot be silently marked converged.
- A code scaffold requires target-monorepo build and security testing; generation does not equal approval.

## Requirements
### Functional Requirements
- **FR-001**: Keep existing SQLite data, path, workspace scope, AI tokens, analysis documentation and Dev Studio files unchanged; preserve independent baseline v1.9.1 and secure backup/restore.
- **FR-002**: All generated artifacts MUST be source-linked, sanitized and scoped by user/team permission.
- **FR-003**: Previous analysis documents and Dev Studio contracts MUST remain accessible.

### Key Entities
- AnalysisRun, BusinessSource, SwaggerVersion, Service, Scenario, ReviewDecision, SDDManifest, DSJob.

## Success Criteria
- **SC-001**: Unit/regression suite and Windows compilation complete successfully.
- **SC-002**: Every new eligible execution exports a read-only SDD package with traceability and convergence status.
- **SC-003**: No raw AI credentials or customer data bundled in release.

## Assumptions
- Spec Kit CLI is a development-tool integration, not an end-user dependency.
- Generated code needs target-monorepo verification to be production-ready.
