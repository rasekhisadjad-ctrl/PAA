# Research and decisions

## Reference
GitHub Spec Kit official workflow pinned at commit 617e9a0a59df6c4c18401fb796ea1dd1fac0c6e2 (2026-11-19 retrieval). Copies and hashes in docs/reference/spec-kit-upstream/. Lifecycle: constitution → specify → clarify → plan → checklist → tasks → analyze → implement → converge. Commands are agent workflows; no assertion that installing a CLI automatically executes them.

## Observed defects before implementation
A1: assistantApply rendered ordinary docs but no sddScopedFiles/sddWriteAnalysis. A2: analysis SDD endpoint used hardcoded original docs path and presence-only cache. A3: studio edits did not refresh implementation hashes. A4: sddManifest included previous manifest checksum while recreating development, creating a stale self-reference. A5: validators only checked file existence. A6: prerequisites hardcoded feature 001. A7: field contracts exported as counts only. A8: generated tasks could imply steps executed without acceptance evidence.

## Decisions
Use shared Go deterministic bundle primitives, fingerprinted inputs and atomic folder publication, not background polling or new DB. Preserve existing runtime and normal release. Expose portable manifest, detailed source contract and trace graph rather than claim an inferred OpenAPI schema is authoritative. Validate actual route inventory and source symbols for 011/012. Keep prior historical lifecycle records as retrospective, never rewrite chronology.

## Alternatives
New DB tables rejected: no need for migration. Rebuilding every page rejected: unnecessary latency. Running a remote AI for deterministic regeneration rejected: credential/latency risk. Target project build cannot be simulated by PAA tests.
