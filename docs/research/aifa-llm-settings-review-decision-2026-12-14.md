# AIFA LLM settings review: decision and corrected evidence

## Scope

The owner supplied an updated comprehensive provider reference on 2026-12-14 and requested an assessment of useful PAA improvements beyond the output limit. The document was read locally as reference data; no included commands were executed. Its raw text, PDF, images, internal links, credential-bearing examples and detailed service contracts are excluded from this public note. A detailed Persian assessment with private-reference page mapping was delivered locally to the owner.

The public [code inventory](aifa-llm-settings-code-inventory-2026-12-14.md) records current PAA behavior at source `90591d6`. That baseline audit predates the new reference; its statement that the external contract had not been supplied describes that audit's scope, not the current research result.

## Corrected conclusion

The updated provider reference explicitly documents **`max_tokens`** as an output-generation allowance. Its name no longer requires guessing. PAA's enterprise adapter currently omits that parameter, so effective behavior depends on the deployed server's defaults and enforcement. Omission does not establish unlimited generation. Provider enforcement, accepted upper limits, reasoning-budget interaction and per-model behavior still need a small authorized acceptance check. No such model request was performed during this review.

The earlier short-PDF exact-key search also missed wrapped thinking and reasoning field names. The previous report is corrected rather than used as absence evidence. Context Mode was the wrong authority for the provider's LLM settings contract.

## Priorities for a future implementation

1. Add explicit stage-appropriate output budgets and complete truncation handling, while retaining successful chunks, pinned sources and legacy data compatibility. Do not copy a provider default blindly into every analysis stage.
2. Apply connection settings consistently to ordinary analysis and the separate read-only tool dialogue. The latter currently bypasses saved thinking/reasoning/streaming/timeout; connectivity probes deliberately use a short nonstreaming request.
3. Evaluate stable generation settings on a fixed nonconfidential evidence set. Keep one answer in normal analysis until multiple-answer handling is intentionally implemented. Avoid indiscriminate repetition penalties or stop strings that can damage technical identifiers or JSON.
4. Evaluate semantic retrieval and documented image input support alongside exhaustive coverage. The current enterprise adapter drops image input; the existing local evidence index is textual rather than embedding-based. New retrieval must preserve team access, source revisions, citations and source coverage.
5. Improve optional metadata-only tracing for stage latency, retries and provider-reported usage before claiming savings. Consider specialized decision scoring only after calibration against analyst judgments; model scores do not approve facts or replace evidence.

No runtime, connection settings, database schema, VERSION or release changed. These are reviewed opportunities, not implemented product capabilities. Provider permissions and real-data quality/cost acceptance remain open. No new numbered feature is required for this read-only research; implementation will require a prospective specification and contract/tests first.

## Independent current integration check

Langfuse supports Go through OpenTelemetry and OTLP/HTTP; the PDF's Python/client examples are not a ready-made Go integration. The [official language guide](https://github.com/langfuse/langfuse-docs/blob/main/content/resources/engineering/opentelemetry-languages.mdx) establishes this integration path. [Official masking guidance](https://langfuse.com/docs/observability/features/masking) requires sensitive span attributes to be removed before export in a pure OpenTelemetry setup. The [current API guidance](https://langfuse.com/docs/api-and-data-platform/features/public-api) identifies OpenTelemetry as the supported trace-ingestion path; the installed organizational version must be checked before implementation. A candidate design would export scoped numeric metadata to an approved deployment, without raw prompts, responses or credentials. Monitoring does not itself reduce generated tokens or guarantee deadline compliance.

## Verification and next action

This is a documentation/source inspection, not a live-provider test. Reviewed relevant table visuals as well as extracted text, including an image-only streaming example; no image-derived credentials or internal backend options are reproduced or promoted to request-contract fields. The next engineering task is output-budget integration and consistent settings across transport paths, followed by explicit synthetic and live acceptance evidence. The owner has requested an assessment in this turn, not activation of these settings.
