---
name: speckit.specify
description: PAA repository adapter for Spec Kit specify
---
# Spec Kit — specify

Goal: Define behavioral scope, independently testable user stories, acceptance criteria, edge cases and source-backed requirements.

1. Read `.specify/memory/constitution.md` and current `.specify/feature.json`.
2. Read the feature under `specs/<feature>/` and preserve traceability and approval status.
3. Follow the **official** Spec Kit specify method when the official CLI/agent is installed; this checked-in file is a PAA project adapter rather than vendored upstream skill code.
4. Never change actual customer data or place secrets in generated artifacts.
5. Keep `source/sdd_assets/constitution.md` synchronized with the root constitution and run validation/tests.

Official reference: https://github.com/github/spec-kit

Pinned workflow: `docs/reference/spec-kit-upstream/templates/commands/specify.md`. Read that workflow before applying this adapter. Active feature is selected dynamically, never hardcoded to 001. Preserve reviewer-owned checklist state; report unexecuted external acceptance explicitly.
