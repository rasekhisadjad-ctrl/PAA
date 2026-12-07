# Product Analysis Agent Constitution

**Version**: 2.0.0 (SDD) | **Authority**: PAA Product Rulebook

## I. Evidence before assertion
Only evidence from the current API document, current team OpenAPI contract and expressly supplied UI evidence may become facts. All inferred rules must be marked as inference, review or unresolved. Do not invent endpoints, fields, sample values or business constraints. Conflicts remain traceable and visible.

## II. Source-of-truth order
Swagger/OpenAPI is authoritative for the technical API contract. UI evidence is authoritative for displayed Persian field labels where a UI exists. Origin API documents remain authoritative for intended business behavior. A conflict is never silently overwritten.

## III. Human approval and quality gates
A generated specification, technical plan, scaffold or review suggestion is NOT equivalent to approved production code. Missing BFF contracts, real application builds, security tests and human decisions are blockers. Maintain named evidence and explicit acceptance criteria.

## IV. Security and isolation
Personal and team workspace access must be enforced at server endpoints. User AI credentials and passwords must not appear in generated artifacts, prompt logs or shared workspaces. Studio must not use another user's AI credentials. Limit file paths and output sizes.

## V. Data continuity
SQLite data, file storage, secret handling, backup and migration must remain backward-compatible. No destructive schema change without a migration, verified backup and rollback procedure. Never bundle real customer data with the distribution.

## VI. UI/UX and documentation
Persian UI and documentation have true RTL direction. Use Vazirmatn, restrained neon, compact explanatory info icons and stable table headers. Service documentation retains canonical ordering, input/output tables, JSON and method conventions.

## VII. Domain and technical boundaries
Analysis Agent produces evidence-backed service/business models, not invented code. Dev Studio consumes only an approved or explicitly review-marked analysis and emits code scaffolds according to configured rules. Swagger source is NOT necessarily the frontend BFF contract. Do not auto-merge unverified output.

## VIII. Traceable SDD lifecycle
For each new analysis and development job, preserve a Spec Kit compatible artifact bundle: spec, plan, research, data model, contracts, tasks, requirements checklist, consistency/traceability evidence, and convergence report. Never claim that steps were executed if only documents were generated.

## Governance
The constitution is read on each specification generation; deviations must be recorded as gaps. Changes require a reviewed version update, regression tests for both agents and an intact rollback baseline.
