# PAA Development Agent Instructions — Spec Kit first

Read `.specify/memory/constitution.md` and `specs/*/spec.md` before editing. Follow the full lifecycle constitution, specify, clarify, plan, checklist, tasks, analyze, implement, converge. Do not claim unexecuted tests. PAA Analysis Agent (source/analysis.go) and Dev Studio (source/studio_next.go, studio_ai_v170.go) must remain compatible with v1.9.1 persisted SQLite and artifact paths. Do not bundle real `data`, `.env`, tokens or private credentials. For every new user feature, add/change a numbered `specs/` feature and associated contract and tests before changing code. Never confuse a generated source scaffold with production-ready code.

## Release variants
Deliver every requested product correction for both Windows variants, Legacy (normal) and SpecKit, by default.

## Corrective SDD cycle / adoption governance
Use pinned official workflows in docs/reference/spec-kit-upstream. Existing 001–011 specs are explicitly retrospective audits; do not pretend the original implementation was spec-first. Feature 012 is the corrective spec-first cycle. Every normative FR must map to an existing task, implementation path and test in traceability.json; scripts/validate_sdd.py and CI enforce this. After reviewed changes, refresh audit hashes using scripts/refresh_sdd_audit.py with a reason, run validator/tests and record new convergence evidence. Never refresh hashes to conceal an unreviewed mismatch. No background SDD work may be added to startup/login. A scaffold and successful cross-compile are not native deployment, live authentication or target monorepo acceptance.

## UI release checks
Verify each new or changed user flow in Persian and English, in both System (Neon) and Dotin themes. Check narrow layouts, keyboard use, error and empty states. Avoid redundant requests, large UI payloads, and AI calls for deterministic work. Validate performance with representative data before publishing.
