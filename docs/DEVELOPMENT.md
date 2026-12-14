# Development and delivery

The maintained application is Go + embedded web assets + native SQLite. Run
commands from the repository root. Read the [agent contract](../AGENTS.md)
before edits and preserve the numbered Spec Kit lifecycle.

Windows needs Git, Python 3.10+, Go 1.27.4 and Node 24 LTS.
PowerShell 5.1 is sufficient on Windows. Linux CI also needs PowerShell 7,
Python, Bash, GCC and libsqlite3-dev. The maintained toolchain is pinned by the
build configuration; the initial snapshot used Go 1.23. Browser checks use only
development dependencies, not runtime dependencies of the Windows executable.

Run the same maintenance commands locally and in CI:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/paa.ps1 check
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/paa.ps1 build
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/paa.ps1 scan -History
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/paa.ps1 smoke
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/paa.ps1 package
```

On Linux use `pwsh -File scripts/paa.ps1 check -Race -Browser`. Browser checks
need `npm ci` and `npx --no-install playwright install --with-deps chromium` first.
Reports and pass/fail/skip counts go to `.artifacts/checks.json`; builds go to
`dist/`. Compilation never substitutes the previously checked-in executable.
The Go language baseline is 1.26 for the pinned portable PDF image reader, with compiler go1.27.4 pinned
by the `toolchain` directive and enforced by the build tool. The initial local
host had no Go compiler, so its original Go baseline could not be executed.
Node 18 ran the initial standalone JS checks; Node 24 is the CI/tooling target.

Packaging requires a clean committed source tree, successful check/build/native
smoke/history scan from that exact revision. It uses an explicit file allowlist,
fixed ZIP entry times and raw file checksums. It refuses stale or failed evidence.
Changing `source/VERSION` on main triggers the Publish Windows version workflow.
It requires full Windows/Linux/browser checks, builds and uploads a complete
draft, then publishes the authorized version ZIP. Failed checks block publication.
Manual dispatch defaults to draft-only unless its publish option is selected.
Source version is authoritative in `source/VERSION`.
The root manifest records release metadata, not copied historical test totals.

Current browser checks are `quality/run-repository-browser.py`, real local HTTP
and disposable SQLite, both locales/themes and desktop/narrow layouts. The old
`run-assistant-browser.py` exercises the retired email/plugin workflow and is
retained for historical use, not represented as current UI acceptance.

At the owner's request, long application checks are deferred for ordinary merges.
The required repository gate runs SDD/Python/JavaScript/pattern checks. Run PAA
quality manually for full Windows/Linux, browser and race checks; they remain
mandatory for new executable releases. Existing Windows failures are listed in
[convergence](../specs/059-github-maintenance/convergence-report.md).

After the quality workflow reaches main, `scripts/paa.ps1 github-setup` enables
the required repository gate without requiring a second reviewer account. The
agent manages routine PRs/merges after checks. No token belongs in Git or chat.
Audit refresh is a reviewed action, never an automatic test or startup step.

Historical notes are preserved in [history](history/README.md). Their original
version claims are not fresh acceptance. Missing fonts, target monorepo checks,
real external credentials and Windows VDI acceptance must be reported honestly.
No customer data is needed to compile or run deterministic tests.

One-time existing delivery: `python scripts/package_existing.py` archives only
the exact recorded 2.0.53 binary from the migration baseline. It refuses changed
bytes, records binary/packaging revisions separately and asserts no fresh native
acceptance. It cannot package a new version or satisfy the new-build release gate.
