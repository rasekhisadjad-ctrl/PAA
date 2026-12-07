# Remote development handoff

- **FR-001** An authenticated client can discover completed analyses from explicitly permitted team workspaces.
- **FR-002** A client can list available Markdown for an analysis and fetch a selected document against the listed revision.
- **FR-003** Unconfigured deployments and clients outside their approved team scope cannot retrieve any analysis over the handoff endpoint.
- **FR-004** The search tool accepts optional team and use-case names, status, workspace, scope, node kind, IDs, completion-date bounds, and paging inputs; empty filters default to completed analyses.
- **FR-005** In personal workspace an authenticated analysis owner can grant or revoke access to a completed analysis revision for the configured development client. Search and downloads enforce the same grant.
- **FR-006** Search exposes the downloadable revision and supported formats. The agent can request a report, service, ambiguity HTML, or ZIP bundle by run and revision using the existing renderers and read scope.
