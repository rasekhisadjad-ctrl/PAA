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
trusted main and always creates a draft; it never publishes automatically.

Browser acceptance uses real login/workspace/dashboard routes with disposable
SQLite. At 390px and 1440px, both locales/themes keep the header controls inside
the viewport, support keyboard login/logout and show error/empty states. The
browser driver asserts containment before accepting a case; the server fixture
alone is not browser acceptance. The header may wrap controls at narrow widths.
