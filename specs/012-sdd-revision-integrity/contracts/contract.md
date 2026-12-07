# Runtime contracts — SDD revision integrity

All routes require existing PAA bearer session, selected workspace and authorized team. Existing exports keep content type/filename conventions.

| Operation | Preconditions | Response / failure |
|---|---|---|
| GET /api/analysis/{id}/sdd | authorized model | 200 manifest JSON; 404 outside scope; 409 no model; 422 generation invalid; 500 disk failure |
| GET /api/analysis/{id}/sdd/download | same | 200 application/zip from verified current revision; same errors |
| POST /api/assistant/conversations/{chat}/apply | owner/workspace, pending proposal, current base revision, no active analysis | 200 updated=true,runId,revision after docs+SDD publish; existing assistantResult errors 422 |
| PATCH /api/studio/v2/jobs/{id}/files | owner, terminal job, .ts/.tsx/.md outside sdd/, matching expectedHash when supplied | 200 sha256,revision; 409 active/conflict; 422 internal SDD edit; 500 write/sync failure |
| GET /api/studio/v2/jobs/{id}/sdd[/download] | visible terminal job, valid existing SDD | 200 manifest/zip; 409 active job; 404 absent/unauthorized; 500 integrity failure |

Atomicity contract: failure before AnalysisRun publication leaves model and DocumentationDir unchanged. Disk files staged for failed candidate are deleted. A studio edit whose SDD refresh fails restores prior content and returns error, with historical copy retained. OS/crash durability across several independent files is not a database ACID transaction; integrity checks block inconsistent exports and backup/rollback remains available.

Manifest contract: relative portable paths only; no drive/absolute/traversal/symlink; at most 1000 members, 8MiB each, 64MiB total; file map is exact and excludes manifest itself. Extra or corrupt member causes failure. Analysis download may rebuild from authorized current model; studio corruption fails closed rather than invent original specification.

Payload schemas are in bundle-contract.schema.json. Authentication failures use existing 401 response. Public errors follow existing {detail:string}. External OAuth and Codex RPC belong to 011 contract, not a fabricated SDD API.
