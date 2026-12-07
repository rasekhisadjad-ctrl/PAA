# Contracts

`GET /api/assistant/providers` returns the caller’s active compatible connections. `POST /api/assistant/conversations/{chat}/send` takes a connection ID and any combination of text, resources and multipart attachments. Source and connection IDs are rechecked on the server.

`POST /api/assistant/mcp` accepts JSON-RPC `initialize`, `ping`, `resources/list`, and `resources/read` using the active PAA bearer session. It lists 100 resources per page with an opaque-to-the-client `nextCursor`. Send that value in `params.cursor` to continue. Clients read source URIs returned by the server. The optional GET event stream returns 405 for authenticated clients. The server uses JSON responses and requires no MCP session ID.
