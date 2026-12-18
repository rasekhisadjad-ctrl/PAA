# Data lifecycle

Use namespaced assistant.db records. Keys include account, workspace and team. Store only provider references, source fingerprint and transcript. On scope change deny reads. No schema change or cross-provider retry.

Existing rows default to the general scope and default budget. Store team reference, date, usage counters and digest in the private room. Do not copy raw operational logs or team data into a shared store.

Add optional room fields and role snapshots to the existing assistant.db JSON record. The full encrypted backup already snapshots that database. No startup migration. Stop background work before rollback. Restore the matching backup before writing with a previous version to avoid discarding new fields.
