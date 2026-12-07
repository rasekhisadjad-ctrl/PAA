# Development and delivery

The maintained application is Go + embedded web assets + native SQLite. Run
commands from the repository root. Read the [agent contract](../AGENTS.md)
before edits and preserve the numbered Spec Kit lifecycle.

Windows needs Git, Python 3.10+ and Go; Node is required for JavaScript checks.
PowerShell 5.1 is sufficient on Windows. Linux CI also needs PowerShell 7,
Python, Bash, GCC and libsqlite3-dev. The maintained toolchain is pinned by the
build configuration; the initial snapshot used Go 1.23. Browser checks use only
development dependencies, not runtime dependencies of the Windows executable.

Maintenance command contract (introduced in the next migration phase):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/paa.ps1 check
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/paa.ps1 build
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/paa.ps1 package
```

Until those commands are delivered, the existing checks are:
`python -X utf8 scripts/validate_sdd.py`, `python -X utf8 scripts/test_validate_sdd.py`,
and `go test -count=1 ./...` / `go vet ./...` from `source`.
Audit refresh is a reviewed action, never an automatic test or startup step.

Historical notes are preserved in [history](history/README.md). Their original
version claims are not fresh acceptance. Missing fonts, target monorepo checks,
real external credentials and Windows VDI acceptance must be reported honestly.
No customer data is needed to compile or run deterministic tests.
