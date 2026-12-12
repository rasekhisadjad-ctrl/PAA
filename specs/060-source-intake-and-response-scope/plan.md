# Technical plan

Stream source ingestion with shared index budgets. Keep credential handling and source version storage unchanged. Separate Swagger operation discovery and document projection from the full technical schema parser. Keep validation errors above the current form.

For public repository roots, reuse bounded GitHub ZIP ingestion with a repository archive response and a GitHub-only redirect policy. No runtime dependency is added. Test the actual import handler with Git removed from PATH and a synthetic HTTPS transport; do not start a server on the user's application port.
