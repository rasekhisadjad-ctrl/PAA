# Codex routing recovery

- **FR-001** Classify the upstream workspace routing timeout during connection or login and show a local actionable message. A running process alone does not imply a connected account.
- **FR-002** On explicit retry after a routing failure restart only the caller’s idle app-server, preserve their login profile and reject restart during active turns or setup.
