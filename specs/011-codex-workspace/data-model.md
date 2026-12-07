# Data model

User preferences, conversations, messages, tool events, proposals and revisions are separate from PAA's existing snapshot. Each conversation records owner, workspace mode, team, Codex thread and monotonic revision. Live jobs retain a captured workspace and revalidate account permissions before tools execute. A proposal includes an analysis fingerprint and the exact candidate model. Applying checks fingerprint, status and permission atomically. Persistent foreign runtime IDs are never accepted without ownership lookup.
