# Intake and Swagger contract

POST /api/businesses/{id}/code-zip accepts one multipart file part.
POST /api/businesses/{id}/code-folder accepts multipart file parts whose filenames contain URL-encoded relative paths.
GitHub ZIP imports keep the existing repository endpoint.
All three activate the saved index only after successful processing.
Swagger service-preview retains the existing JSON shape with service keys and section memberships. The operation key is HTTP method and endpoint.
POST /api/businesses/{id}/code-files takes up to 128 source or archive parts.
POST /api/businesses/{id}/analysis-hint takes an optional hint field and up to eight file parts. Saving is atomic. At least one of text or files is required.
A new analysis accepts a language preference for generated prose.

POST /api/businesses/{id}/code-repository with github=true, an ordinary public repository URL and no token does not require Git. Empty branch means HEAD; an explicit ref is preserved. Repository archives share the 100 MiB download and existing indexing limits. A failed transfer never activates a partial source. Private/token and directory/file imports keep their existing Git path.

Public repository archives use the GitHub zipball API and retry through codeload when that API is unreachable, forbidden, missing or returns a server failure. Rate limits and capacity failures are not retried. Only a single HTTPS redirect to codeload.github.com is followed; no authorization header is sent. The existing Git transport stays preferred when installed; a missing Git executable or a failed public root clone invokes this two-minute archive fallback. Expired/canceled clone contexts are not retried.
