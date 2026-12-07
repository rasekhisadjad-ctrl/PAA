# [PROJECT_NAME] Constitution

**Version:** [SEMVER] | **Status:** Draft

## Fundamental principles

1. **Evidence and traceability** — requirements must link to verified sources.
2. **Security and workspace isolation** — no secrets in specifications.
3. **Data continuity** — any database schema change requires migration and rollback.
4. **Quality gates** — TypeScript, tests, integration build and human review are explicit acceptance gates.
5. **No fabricated compliance** — creating a document does not complete implementation.

## Governance

- Every change MUST update `spec.md`, `plan.md`, and `tasks.md` and record any constitution exceptions.
- Amendments require version bump, review, and checked rollback.
