# Intake and Swagger contract

POST /api/businesses/{id}/code-zip accepts one multipart file part.
POST /api/businesses/{id}/code-folder accepts multipart file parts whose filenames contain URL-encoded relative paths.
GitHub ZIP imports keep the existing repository endpoint.
All three activate the saved index only after successful processing.
Swagger service-preview retains the existing JSON shape with service keys and section memberships. The operation key is HTTP method and endpoint.
POST /api/businesses/{id}/code-files takes up to 128 source or archive parts.
POST /api/businesses/{id}/analysis-hint takes an optional hint field and up to eight file parts. Saving is atomic. At least one of text or files is required.
A new analysis accepts a language preference for generated prose.
