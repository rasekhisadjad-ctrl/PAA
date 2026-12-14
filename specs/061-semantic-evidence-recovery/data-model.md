# Additive analysis metadata

aiSemanticCheckpoint retains DOC:n and SERVICE:n root completion booleans. aiSemanticRecoveryCheckpoint is a map of root key to child completion map. Only a wholly completed child plan marks its root complete. aiSemanticRequestStats maps root keys to aggregate attempts, elapsedMs, inputBytes and lastSucceeded; no raw request or response is retained. Resume copies both additive maps. Old analyses without them continue normally. Existing SQLite/artifact layout is unchanged.
