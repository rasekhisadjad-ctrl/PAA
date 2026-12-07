---
description: PAA Spec Kit compatible implement phase
---

# PAA Spec Kit: implement

Change Go/JavaScript modules only against approved specs; include tests and do not mark target build complete without execution.

## Required checks

- Read `.specify/memory/constitution.md` before proceeding.
- Check source links, workspace access and data migration implications.
- Never expose credentials or tokens in documentation.
- Do not claim official `specify-cli` execution when only project adapters ran.
- Execute and record relevant tests; preserve rollback baseline.

**Note:** Project-specific command specification, not a verbatim upstream GitHub Spec Kit command.
