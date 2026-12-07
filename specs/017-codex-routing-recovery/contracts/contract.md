# Contracts

POST /api/assistant/connect?restart=1 replaces an idle caller-owned runtime and rechecks the account. The upstream routing timeout returns 503 and code CODEX_ROUTING_TIMEOUT. Pending login or setup returns 409 for restart.
