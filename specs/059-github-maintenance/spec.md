# GitHub maintenance and reproducible delivery

Status: specified before maintenance implementation, 2026-12-07.
Input: owner-approved migration plan in this conversation.

## Clarifications

The repository stays public under MIT. There is one maintained product; Legacy
packages are historical evidence, not a second maintained source tree. The owner
delegates routine branch/PR review and merges to the agent after successful
required checks (his subsequent explicit instruction). Final executable
publication of numbered versions is now authorized by the owner's subsequent
request: keep a ZIP in Releases for every new version. Existing history is preserved. No database
migration or application API contract change is requested. Implementation uses
the pinned Spec Kit workflows as guidance; it does not claim an unavailable
official CLI was executed. Requirements are extended before each delivery phase.

## Functional requirements

- **FR-001** The reviewed inventory shall hash allowlisted text using LF-normalized bytes and binary files using unchanged bytes. Content changes must still fail validation. Historical evidence and pinned upstream checksums retain their original meaning.
- **FR-002** The trace validator and its negative tests shall run with UTF-8 on Windows and Linux, resolve the configured active feature safely, and support real Python unittest references in addition to existing Go test references. A negative test shall establish that the unmodified gate passes before testing a mutation.
- **FR-003** Repository cleanup shall preserve historical document contents and required Spec Kit/runtime assets, retain one canonical copy of identical reports, exclude local data/secrets/build output, and provide a Persian entry guide for an analyst. The owner-approved policy is one active product with historical Legacy only.
- **FR-004** A single version file shall drive application health/startup and release tooling. Builds shall require the pinned supported Go toolchain; unavailable toolchains and missing visual assets shall be disclosed rather than replaced with old executables.
- **FR-005** One PowerShell entry point shall run checks and build Windows x64 into ignored output. Checks record actual pass/fail/skip counts, revision, dirty state and logs, return failure when any required tool/check fails, and never invoke AI or customer services.
- **FR-006** CI shall provide Windows/Linux checks and controlled browser/race checks, with read-only default permissions and immutable action references. At the owner's explicit deferral of lengthy tests, ordinary merges require the repository checks (SDD, Python, JavaScript and pattern scan); full application checks remain manual and mandatory for newly built releases. The gate must require all checks selected for that mode and label deferred checks honestly. Login/workspace/dashboard acceptance covers both locales/themes, keyboard, error/empty states and contained narrow layouts. Templates explain delegated review; remote settings are never claimed applied without a successful API result.
- **FR-007** Newly built packages shall require successful full checks, history scan, matching build metadata and native startup evidence for the same clean revision. Only allowlisted executable/support/license files enter the ZIP, with version, source revision and raw SHA-256 checksums. Release automation runs on trusted main, uploads all assets to a draft first, then publishes authorized version releases only after successful upload. A version change on main requests this process. Failed checks never substitute an old executable under a new version. The old tracked EXE is removed only after a working replacement delivery exists; its local installation copy is preserved.
- **FR-008** All 40 Matt Pocock and six Ponytail skills already requested by the owner shall be available as complete repository-scoped files after a fresh clone, with attribution, licenses and a verifiable inventory. Shared VS Code tasks shall be tracked while credentials/data/caches remain ignored. Agent guidance addresses the owner as Sajad in concise informal Persian, explains sensitive implications and offers step-by-step explanation on request.
- **FR-009** The first download may repackage only the existing 2.0.53 executable, verified against the exact migration baseline and its recorded raw hash. The archive identifies the binary source separately from packaging source, includes a fixed support/license allowlist and checksums, and explicitly states that no fresh native acceptance occurred. README begins with ZIP download, extraction and EXE execution, followed by the bundled guarded port-stop command. It never tells users to terminate an unrelated service automatically.
- **FR-010** Agent guidance shall give Sajad an approximate duration before starting work and update it when the estimate changes; this preference travels with the repository and is stored in his local personal instructions.
- **FR-011** A versioned project workboard shall preserve added, deferred, blocked and unresolved tasks across sessions/devices. Entries have stable IDs, separate importance/urgency ratings, reasons, status, next step and source/dependency pointers. Guidance requires reading and reconciling the board before work/status reports, recording interruptions without losing the active objective, and showing a compact progress checklist. Deferred tests never disappear or become completed without evidence. Only verified deadlines affect urgency; the board does not imply background reminders or synchronization of an unopened/outdated clone. Spec task files remain the detailed acceptance authority.

## Acceptance scenarios

1. Given the same CMD content checked out as CRLF or LF, inventory validation gives the same answer; changing a command is detected.
2. Given binary bytes containing CRLF, changing them to LF changes the digest.
3. Given an unmapped requirement, missing test, wrong active feature or code drift, the validated baseline passes first and the mutated tree fails.
4. Given the approved migration baseline, old evidence and upstream provenance remain byte-identical.

## Success criteria

Each normative requirement has a task, implementation and executable test.
Release claims identify actual test runs, skipped tests and external gates.
Native Windows, external identity and browser acceptance are separate gates.

## Planned subsequent phases

Organize documentation; add check/build/package tools and a supported toolchain;
run Windows/Linux/browser CI; prepare attributable draft releases. Each phase
extends this specification and trace before its production implementation.
