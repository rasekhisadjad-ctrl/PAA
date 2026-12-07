# GitHub maintenance and reproducible delivery

Status: specified before maintenance implementation, 2026-12-07.
Input: owner-approved migration plan in this conversation.

## Clarifications

The repository stays public under MIT. There is one maintained product; Legacy
packages are historical evidence, not a second maintained source tree. The owner
approves merges and final publication. Existing history is preserved. No database
migration or application API contract change is requested. Implementation uses
the pinned Spec Kit workflows as guidance; it does not claim an unavailable
official CLI was executed. Requirements are extended before each delivery phase.

## Functional requirements

- **FR-001** The reviewed inventory shall hash allowlisted text using LF-normalized bytes and binary files using unchanged bytes. Content changes must still fail validation. Historical evidence and pinned upstream checksums retain their original meaning.
- **FR-002** The trace validator and its negative tests shall run with UTF-8 on Windows and Linux, resolve the configured active feature safely, and support real Python unittest references in addition to existing Go test references. A negative test shall establish that the unmodified gate passes before testing a mutation.
- **FR-003** Repository cleanup shall preserve historical document contents and required Spec Kit/runtime assets, retain one canonical copy of identical reports, exclude local data/secrets/build output, and provide a Persian entry guide for an analyst. The owner-approved policy is one active product with historical Legacy only.
- **FR-004** A single version file shall drive application health/startup and release tooling. Builds shall require the pinned supported Go toolchain; unavailable toolchains and missing visual assets shall be disclosed rather than replaced with old executables.
- **FR-005** One PowerShell entry point shall run checks and build Windows x64 into ignored output. Checks record actual pass/fail/skip counts, revision, dirty state and logs, return failure when any required tool/check fails, and never invoke AI or customer services.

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
