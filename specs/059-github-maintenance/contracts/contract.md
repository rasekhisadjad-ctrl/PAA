# Maintenance contract

Hash policy sha256-text-lf-v1 replaces CRLF with LF only for the explicit text
extension/name allowlist. It does not strip whitespace, rewrite Unicode, remove
BOMs or change binary bytes. Unknown policies fail closed. Legacy unversioned
inventories retain raw-byte interpretation. Pinned upstream checksums stay raw.
Python test references resolve inside the repository to real unittest methods.
Validation exits zero only after every gate succeeds; refresh requires a reason.


## Check/build/package contract

`paa.ps1 check [-Browser] [-Race]` writes `.artifacts/checks.json` with revision,
dirty state, per-command return codes/log paths and actual test-event counts.
`build` requires Go 1.27.4 and writes Windows x64 EXE plus `dist/build.json`.
`smoke` executes only on Windows, against disposable data, and records the exact
EXE hash. `scan -History` reads bounded historical ZIP contents without extraction.
`package` requires successful same-clean-revision reports and an unchanged EXE;
it publishes only the fixed executable/support/license allowlist to an ignored
ZIP with a source-linked release manifest and raw SHA256SUMS. No copied runtime,
SQLite or environment file enters the package. `github-setup` refuses to enable
a required gate until its workflow is on main. The release workflow validates
trusted main and uploads a complete draft before publishing authorized versions.
Changing source/VERSION on main requests a release; failed full checks block it.
Ordinary merge checks are repository-only while the owner's application-test
deferral is active. Manual full checks remain available and mandatory for builds.

The one-time existing-binary archive is not a build of current source: version
2.0.53 and its SHA-256 must match bdeb3c3df591b4c66c50072fe3df5e2aaf6e6a8c.
Its manifest distinguishes binarySourceRevision and packagingRevision and records
unexecuted acceptance. README directs users to STOP_PRODUCT_ANALYSIS_AGENT.cmd
before retrying an occupied 8765 port; that script kills PAA only, not other apps.

Browser acceptance uses real login/workspace/dashboard routes with disposable
SQLite. At 390px and 1440px, both locales/themes keep the header controls inside
the viewport, support keyboard login/logout and show error/empty states. The
browser driver asserts containment before accepting a case; the server fixture
alone is not browser acceptance. The header may wrap controls at narrow widths.

## Shared workboard

WORKBOARD.md is the project-level queue, not a second acceptance checklist.
Spec tasks and executable evidence determine completion. Importance and urgency
are independently rated 1-5; 4-5 is high. Sort quadrants important/urgent,
important/not urgent, not important/urgent, neither; within each sort by
2*importance+urgency, verified deadline and stable ID. A prerequisite may precede
its dependent with an explanation. Blocked/deferred items stay visible but are
not suggested as executable next actions until their conditions change.
Capture incoming requests before switching work, preserve the current handoff,
and separate proposed ideas from authorized work. Never invent deadlines.
Start/update/final progress checklists distinguish completed, active and next
steps. Read the latest available board before reports; disclose stale/local-only
state. No personal secrets enter this public repository.
