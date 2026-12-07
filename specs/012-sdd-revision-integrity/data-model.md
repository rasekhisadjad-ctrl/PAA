# Data model

| Entity | Fields / constraints | Lifecycle |
|---|---|---|
| Analysis input fingerprint | analysis JSON, source IDs, workspace/team/business, run status, open-review count, generator schema | changes invalidate cache |
| Bundle manifest | feature, phase, analysisId, generatedAt, filesSha256 | no self-checksum; every actual member covered |
| revision-input.json | schemaVersion, sourceFingerprint, reviewOpen | linked by manifest hash |
| source-contracts.json | serviceId, method/endpoint/effectiveContract, requestFields, responseFields | evidence preserved verbatim from normalized model |
| Trace relationship | requirement, source location, serviceId, task, acceptance test state | generated checks distinct from unexecuted target tests |
| Implementation manifest | sourceSpecSha256, generatedSourcesSha256, status, unverified gates | editing invalidates approval; original spec retained |

No SQL schema change. Existing AnalysisRun DocumentationDir is the publication pointer; prior directory remains rollback evidence. Staging is discarded on unsuccessful commit. Existing old runs gain revision-input only on explicit SDD request.
