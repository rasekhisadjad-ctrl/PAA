# Code repository import

POST /api/businesses/{id}/code-repository accepts the existing GitHub repository value or a GitHub file page URL in name. Branch and token are optional. Success retains the existing JSON response.

Anonymous imports with a simple ref use the GitHub raw-file host first. Authenticated imports and refs containing a slash use the Contents API. A forbidden anonymous request is reported without assuming the repository is private.
