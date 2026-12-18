# Data lifecycle

Use namespaced assistant.db records. Keys include account, workspace and team. Store only provider references, source fingerprint and transcript. On scope change deny reads. No schema change or cross-provider retry.

Existing rows default to the general scope and default budget. Store team reference, date, usage counters and digest in the private room. Do not copy raw operational logs or team data into a shared store.
