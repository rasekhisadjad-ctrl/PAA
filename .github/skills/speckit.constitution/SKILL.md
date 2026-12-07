---
name: speckit.constitution
description: PAA repository adapter for Spec Kit constitution
---
# Spec Kit — constitution

Goal: Update project rules and record versioned governance changes; never dilute provenance or rollback policy.

1. Read `.specify/memory/constitution.md` and current `.specify/feature.json`.
2. Read the feature under `specs/<feature>/` and preserve traceability and approval status.
3. Follow the **official** Spec Kit constitution method when the official CLI/agent is installed; this checked-in file is a PAA project adapter rather than vendored upstream skill code.
4. Never change actual customer data or place secrets in generated artifacts.
5. Keep `source/sdd_assets/constitution.md` synchronized with the root constitution and run validation/tests.

Official reference: https://github.com/github/spec-kit
