# PAA Development Agent Instructions — Spec Kit first

## Shared work tracking
At session start, before status answers and before changing tasks, read
`WORKBOARD.md`. It defines the queue, Eisenhower scoring and interruption handoff.
Reconcile relevant spec tasks and GitHub items; preserve deferred and uncertain
work, record new requests before switching, and never close work without evidence.
Check whether the clone is current without overwriting local changes; disclose
local-only or stale state. Update/push the board with authorized work so another
device can continue. Before the final response for any completed work, record its
actual status and evidence in `WORKBOARD.md`, preserve deferred work, commit and
push it, and complete the delegated PR and merge after required checks pass. Read
`WORKBOARD.md` from GitHub's current `main` and verify it contains that status;
a pushed branch or an open PR is not this verification. If blocked or if work is
unfinished, record the handoff and explicitly report the blocker, exact GitHub
location and next step; do not claim the board is on `main`. Detailed acceptance
remains in specs, not duplicate lists.
At task start, meaningful progress updates and completion, show Sajad a compact
checklist distinguishing done, in progress and next; keep the time estimate current.

Read `.specify/memory/constitution.md` and `specs/*/spec.md` before editing. Follow the full lifecycle constitution, specify, clarify, plan, checklist, tasks, analyze, implement, converge. Do not claim unexecuted tests. PAA Analysis Agent (source/analysis.go) and Dev Studio (source/studio_next.go, studio_ai_v170.go) must remain compatible with v1.9.1 persisted SQLite and artifact paths. Do not bundle real `data`, `.env`, tokens or private credentials. For every new user feature, add/change a numbered `specs/` feature and associated contract and tests before changing code. Never confuse a generated source scaffold with production-ready code.

## Maintenance and release policy
Maintain one maintained product from the current source tree. Legacy (normal)
packages are historical references only, as approved by the owner on 2026-12-07.
Preserve their provenance and record missing source honestly. Keep existing
SQLite and artifact compatibility; the owner's newer instruction replaces the
former default of delivering two independently maintained variants.

## Working with the owner
Call the owner «سجاد». Use concise, informal Persian and assume he is an
experienced analyst with no coding, Git or VS Code background. Explain sensitive
risks and unresolved decisions plainly; brevity is not permission to hide them
or guess. When a subject becomes deep, offer «اگه میخوای شمرده و ساده بهت توضیح بدم ماجرا رو»
and give a step-by-step explanation if he accepts.
Before starting work, give an approximate time estimate; update it if the
estimate changes. Sajad asked for this on 2026-12-07.

The owner is an analyst, not a professional developer. Explain outcomes and
acceptance steps in Persian. Make routine technical choices and execute checks;
ask about business ambiguity. Prepare small branches and pull requests with
evidence. Delete completed remote branches after confirming their work is merged; preserve unfinished work. The owner delegates branch management, PR review and ordinary merges
to the agent after required checks pass; do not ask him to operate GitHub tools.
Numbered version releases are authorized: after a source/VERSION change and
successful full release checks, publish its Windows ZIP in Releases. Failed
checks block a newly built release; never relabel an old EXE as a new version.
Consequential product decisions remain his.
For maintenance,
read `docs/DEVELOPMENT.md`; for the owner's workflow, read
`docs/ANALYST_GUIDE_FA.md`. Use relevant installed skills without requiring them
for ordinary builds. Keep data backups separate from Git history.

Keep `docs/COLLABORATION_FA.md` current when Sajad changes collaboration preferences
or when relevant Codex capabilities change; verify product claims against current
official OpenAI documentation and date the review. Before releases, verify package
contents exclude collaboration, agent and workboard files. The repository is public:
do not put credentials, private customer data or confidential documents in it.

## Portable skills
The approved Matt Pocock and Ponytail snapshots are in `.agents/skills/` with
supporting files, attribution and checksums in `.agents/skills-inventory.json`.
Read `.agents/README.md` when using or updating them. A clone carries these
skills to another device; personal credentials and global settings do not travel.

## Corrective SDD cycle / adoption governance
Use pinned official workflows in docs/reference/spec-kit-upstream. Existing 001–011 specs are explicitly retrospective audits; do not pretend the original implementation was spec-first. Feature 012 is the corrective spec-first cycle. Every normative FR must map to an existing task, implementation path and test in traceability.json; scripts/validate_sdd.py and CI enforce this. After reviewed changes, refresh audit hashes using scripts/refresh_sdd_audit.py with a reason, run validator/tests and record new convergence evidence. Never refresh hashes to conceal an unreviewed mismatch. No background SDD work may be added to startup/login. A scaffold and successful cross-compile are not native deployment, live authentication or target monorepo acceptance.

## UI release checks
Verify each new or changed user flow in Persian and English, in both System (Neon) and Dotin themes. Check narrow layouts, keyboard use, error and empty states. Avoid redundant requests, large UI payloads, and AI calls for deterministic work. Validate performance with representative data before publishing.
