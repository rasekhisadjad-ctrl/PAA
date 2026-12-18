# Runtime removal

20 Node tests and all five quality scripts passed with Node 24.24.0. JS syntax checked. Test-only mux exercises historical job fixtures. The production mux has explicit negative coverage. Go, race, full browser and Windows checks require CI. No native or provider result asserted.

Release evidence: PR 30 merged at f0d8dcb. GitHub run 50195065407 passed repository, Windows, Linux, browser, race, smoke and package jobs. Tag v2.0.57 targets that commit. Archive SHA-256 from the release API is recorded in RELEASE_MANIFEST_CURRENT.json. Target VDI and live providers remain unverified.
