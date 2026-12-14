# Enterprise AI settings and timeout review — 2026-12-14

**Correction after the owner's later comprehensive reference:** the provider explicitly documents `max_tokens`; its name is no longer unconfirmed. PAA still omits an explicit enterprise output cap, which is not proof of unlimited server generation. The original short-PDF search also missed wrapped thinking/reasoning names. See the [updated decision](aifa-llm-settings-review-decision-2026-12-14.md) and [code inventory](aifa-llm-settings-code-inventory-2026-12-14.md). The historical implementation observations below retain their stated source baseline; the original follow-up requests must not be used to ask the owner again for a field name now established by the new reference.

## Result and scope

Read-only review of PAA 2.0.55 source at `4a7d5385e2ed227c25d7d4f2e79ba998100daea3`, the locally supplied General Chatbot v13 PDF, historical integration notes and a locally supplied failure log. No customer documents, raw logs, credentials or private contract text are reproduced here. No live enterprise request, installation, setting change or application behavior change was performed. The new owner-relayed administrator advice is evidence that output budgeting should be investigated; it does not specify a tested JSON field, accepted range or per-model reasoning semantics.

**The enterprise transport currently omits an output-token cap.** This is intentional historical behavior, not an absent search result: the adapter only maps `max_output_tokens` to `max_tokens` for non-enterprise providers, and a regression test explicitly rejects sending `max_tokens` to the enterprise endpoint. Other LLM settings already exist in the product. Adding a local maximum to a caller does not currently enforce it on an enterprise HTTP request.

## Evidence inventory

- [Transport adapter](../../source/ai_compatible.go): `compatibleChat`, especially the `!entOK` condition around `max_tokens`, enterprise settings and the 300-second timeout ceiling.
- [Enterprise save/test handlers](../../source/ai_enterprise_handlers.go): `enterpriseSaveInput`, `enterpriseInputValid`, `enterpriseConnectionConfig`, `enterpriseCheckModel`.
- [Configuration envelope](../../source/ai_enterprise.go): `enterpriseCallConfig`, `makeEnterpriseToken`; the credential is not examined or published by this review.
- [Settings UI](../../source/web/enterprise_ui.js): advanced thinking, reasoning, timeout and streaming controls; no output-token budget field.
- [Existing wire regression](../../source/ai_enterprise_v1612_test.go): `TestEnterpriseHeadersModelsAndUsage` checks thinking/reasoning and rejects the unconfirmed `max_tokens` parameter. This review inspected the test; it did not rerun Go or a live provider.
- [Historical integration note](../history/quality/RELEASE_NOTES_v1_7_0_FA.md): settings and the unresolved `max_tokens` / `max_completion_tokens` contract are recorded. The imported source baseline commit `3229a3e` already contains the omission and settings; this is not evidence of when the original implementation was first authored.
- Local General Chatbot v13: all 14 pages contain extractable text. The original exact-key inspection missed wrapped `enable_thinking` and `reasoning_effort` names; the later page-by-page review confirmed their presence on pages 7–8. The two page-4 images were subsequently inspected: a business-key panel and a blank image, not an LLM settings table. The short document did not establish the output-cap field; the owner's later comprehensive reference does. Private document text, images and credentials are not published here.

## Current effective settings

| Setting | UI / storage / outgoing enterprise request | Finding |
| --- | --- | --- |
| Thinking | Stored as `EnterpriseThinking`; sent as `enable_thinking` | Implemented; false when unset. Actual value for the historical failed run was not reconstructed. |
| Reasoning effort | Stored as `EnterpriseReasoning`; sent as `reasoning_effort` | Implemented; default `medium`; local validator accepts `low`, `medium`, `high`, `xhigh`, `max`, `xmax`. Provider acceptance of every level was not retested. |
| Timeout | Stored as `EnterpriseTimeout`; used by HTTP client | Settings API accepts 60–300 seconds, default 300. Connection probe overrides to 30. A timeout is a wall-clock deadline, not a token budget. |
| Streaming | Stored as `EnterpriseStreaming`; sent as `stream` and optional usage options | Implemented SSE reader; false when unset. Streaming alone does not impose an output/reasoning limit or remove the total HTTP deadline. |
| Output maximum | No enterprise UI, persisted setting or wire field | No explicit request cap. Internal `max_output_tokens` values are intentionally dropped for enterprise; this does not establish the server's default or unlimited generation. |
| Temperature / explicit thinking-token budget | No dedicated enterprise settings in the inspected path | Not implemented here; support in the provider contract is unconfirmed. |
| Context capacity | One-million-token constant and 2 MiB serialized-body guard | Not a provider-tokenizer count. The constant is not used as a dynamic input+output budget check. |

The semantic pipeline asks the shared caller for an 8,500-token output allowance, but the enterprise adapter drops it. Even the connectivity probe's internal 64-token allowance is dropped. For other compatible providers the mapping exists and is capped at 8,000. See [bounded caller](../../source/ai_resilient.go) and [semantic pipeline](../../source/semantic_pipeline.go).

## What the timeout evidence proves

The local failure sample has four chunk diagnostics around 300,000 ms and HTTP status 0, with one of five semantic parts successful. It contains neither request-level input-token counts nor a provider context-limit rejection. This establishes that the saved calls reached a timeout boundary; it does not establish that the one-million-token context limit was exceeded, nor identify whether reasoning, output generation, queueing or network latency consumed the time. The separate disk-full rendering failure from the earlier investigation is not an LLM context error.

PAA already splits document extraction into 9,500-character segments, passes at most three service contracts per enrichment group, limits sampled fields and selects a 5,600-character relevant document excerpt. This is existing context reduction, not a tokenizer-enforced million-token budget or a persistent search index. Instructions, contracts, schemas and tool definitions also contribute to the actual request. The input is not simply an unfiltered full application log.

Current source has bounded HTTP retries plus a later recovery pass for selected failures. Repeated work may increase latency and resource consumption; a timeout without provider usage cannot be counted as zero billed tokens or assigned a guessed charge. [Usage accounting](../../source/analysis_insights.go) intentionally distinguishes reported usage from unreported requests.

## Meaning of the administrator's suggestion

An output cap is worth implementing once the enterprise field is confirmed. It can bound generation and may reduce latency, but it does not shorten existing input, fix an oversized input by itself, or guarantee a response before the deadline. A cap set too low can truncate JSON and discard useful analysis; PAA already recognizes `finish_reason=length` as an incomplete response.

For comparison only, the [OpenAI Chat Completions reference](https://developers.openai.com/api/reference/resources/chat/subresources/completions/methods/create) describes `max_completion_tokens` as covering generated output and reasoning tokens; legacy `max_tokens` has model restrictions. Its [token-counting guidance](https://developers.openai.com/api/docs/guides/token-counting) also distinguishes visible output from total generated tokens. These are **not** proof that AIFA aliases implement the same contract. Do not copy a parameter solely because the endpoint is OpenAI-compatible.

The administrator needs to confirm, preferably with a successful minimal request for each model:

1. Exact field: `max_tokens`, `max_completion_tokens`, or another name; whether it is enforced rather than silently ignored.
2. Allowed range/default and whether the limit includes hidden reasoning and visible JSON output.
3. Interaction of `enable_thinking` with `reasoning_effort`, recommended analysis settings, and the termination/usage metadata on limit or timeout.

Do not include a real access token in that example. The owner was asked whether such a sample already exists. No administrator was contacted by the agent.

## Proposed implementation order, not implemented

1. Specify the confirmed enterprise output cap and its persistence/UI contract in a numbered feature. Preserve old SQLite settings with an explicit compatible default; do not silently change existing users' thinking settings.
2. Test the actual serialized request, model-specific validation, the short connection probe and truncated JSON handling with a synthetic local server. Then verify enforcement with an explicitly authorized small non-confidential provider test. Record actual usage and termination reason.
3. Introduce a whole-request budget based on supported token accounting, with space reserved for output/reasoning; keep body bytes and tokens labeled separately. Diagnose time-to-first-byte, total duration, payload size and reported usage without storing prompts or secrets in public logs.
4. Evaluate selective retrieval independently, following the [Context Mode feasibility review](context-mode-feasibility-2026-12-14.md). Preserve exhaustive extraction of services/rules and evidence citations. Compare coverage and provider-reported total usage against the same baseline; no guaranteed saving percentage or unlimited quota is claimed.

Research is complete; runtime implementation and provider acceptance remain open. No new executable release is requested by this review.
