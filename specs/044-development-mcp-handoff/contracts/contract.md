POST /api/integrations/development/mcp, JSON-RPC over Streamable HTTP, bearer authentication.

- paa_list_completed_analyses: optional teamId, businessId, beforeRunId.
- paa_list_analysis_files: runId; returns revision and filenames.
- paa_read_analysis_file: runId, revision, filename; returns an embedded text/markdown resource.

`paa_search_analyses` accepts an empty object or optional teamName, useCaseName,
status, workspace, serviceScope, nodeType, teamId, businessId, runId,
swaggerVersionId, apiDocSourceId, completedFrom, completedTo, limit and beforeRunId.
The human session can PUT `/api/analysis/{id}/development-share` with
`{"shared":true}` or `{"shared":false}`. MCP credentials confer no write access.

`paa_get_analysis_document` takes runId, revision and format, with optional
documentType, serviceIndex, exportStyle and bundleFormat. The response includes
file metadata as JSON text and an embedded resource as text or base64 blob.
