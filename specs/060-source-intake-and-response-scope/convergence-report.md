# Convergence report

## 2026-12-12 public repository portability

The actual handler regression, with Git absent from PATH and disposable SQLite, failed before the fix on 28f2f05 (workflow 48975930357): root import returned the reported 422 error and an explicit branch returned 400 without attempting an archive request. Public repository roots fall back to bounded HTTPS archive ingestion if Git is missing or cloning fails; working Git transport remains available. Selected refs, API-to-codeload fallback and prior-source preservation are tested. Redirect tests restrict public downloads to the archive host without credentials. A local HEAD probe returned API archive 403 and codeload 200; a subsequent full GET to codeload returned 403 too, so live archive download is not accepted. Full validation of the final code is pending; no fresh executable or live VDI acceptance is claimed. Original AI timeouts and unavailable source-version recovery are separate open work.

Linux Go suite, JavaScript suite and a Chromium DOM check are the local verification gates. The Chromium check covers both themes and languages, a constrained viewport, error dismissal, preserved form input, and per-section service selection. GitHub alternate endpoint tests use synthetic responses and never send a real token. The live organizational VDI and a new native Windows distribution remain external verification gates.

The follow-up passed the Linux Go suite and JavaScript suite. A Chromium fixture checked direct multi-file selection and combined hint submission across four theme and language combinations. GitHub path parsing is covered by regression tests. Private GitHub and native Windows/VDI access remain unverified.
