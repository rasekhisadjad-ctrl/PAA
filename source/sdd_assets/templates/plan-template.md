# Implementation Plan: [FEATURE]
**Branch**: `[###-feature-name]` | **Spec**: `spec.md`
## Summary
[Evidence-derived requirement and design direction]
## Technical Context
**Language/Version**: Go 1.23 / JavaScript / HTML  
**Primary Dependencies**: Go stdlib, SQLite storage backend  
**Storage**: SQLite and managed artifacts  
**Testing**: `go test ./...`, `go vet ./...`, Windows cross-build, UI regression  
**Target Platform**: Windows x64 (local-first)
## Constitution Check
[Gates determined by `.specify/memory/constitution.md`]
## Design
- Research: `research.md`
- Model: `data-model.md`
- Contracts: `contracts/`
- Quickstart: `quickstart.md`
## Project Structure
`source/` Go server, `source/web/` UI, `.specify/` policy, `specs/` features
## Complexity Tracking
[Deviations and approved rationale]
