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
```

On Linux use `pwsh -File scripts/paa.ps1 check -Race -Browser`. Browser checks
need `npm ci` and `npx --no-install playwright install --with-deps chromium` first.
Reports and pass/fail/skip counts go to `.artifacts/checks.json`; builds go to
`dist/`. Compilation never substitutes the previously checked-in executable.
The checked-in Go language baseline remains 1.23, with compiler go1.27.4 pinned
by the `toolchain` directive and enforced by the build tool. The initial local
host had no Go compiler, so its original Go baseline could not be executed.
Node 18 ran the initial standalone JS checks; Node 24 is the CI/tooling target.
Audit refresh is a reviewed action, never an automatic test or startup step.

Historical notes are preserved in [history](history/README.md). Their original
version claims are not fresh acceptance. Missing fonts, target monorepo checks,
real external credentials and Windows VDI acceptance must be reported honestly.
No customer data is needed to compile or run deterministic tests.
