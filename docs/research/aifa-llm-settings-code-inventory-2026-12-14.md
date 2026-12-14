# AIFA LLM settings: PAA code inventory — 2026-12-14

**Subsequent provider-reference review:** the owner has now supplied the comprehensive document and it establishes the `max_tokens` field. See the [updated decision](aifa-llm-settings-review-decision-2026-12-14.md). The code behavior below remains relevant; references to a missing external artifact describe the earlier source-only audit, not the current research state. Live enforcement and model-specific bounds remain untested.

## Scope and evidence boundary

Read-only source investigation of PAA at `90591d6aac8d51ab5e3ecf38eedad6eecfbe543e`. This note describes PAA's implemented controls and outgoing requests. It is not an inventory of an authenticated AIFA **LLM Settings** page: that page was not supplied to this code investigation. No private files, credentials, actual saved settings, live provider requests or user data were examined. No application or setting was changed. Only this public-safe note was added; no tests were executed.

The earlier [enterprise review](enterprise-token-budget-review-2026-12-14.md) is a research lead, not an independent provider contract. Its original exact-key PDF search missed wrapped field names; the coordinator is correcting that finding using a separate document review. This note does not repeat the original absence claim. Public source code proves what PAA sends; it does not prove that the deployed provider accepts or enforces every option.

## Controls actually exposed by PAA

Sources: [settings UI](../../source/web/enterprise_ui.js), [save input and validation](../../source/ai_enterprise_handlers.go), [configuration envelope and validators](../../source/ai_enterprise.go), [persisted connection fields](../../source/types.go), and [safe connection response](../../source/server.go) (`publicAI`).

| PAA control | Local defaults and allowed values | Persisted/request effect |
| --- | --- | --- |
| Connection title | Whitespace trimmed; blank becomes the Persian enterprise AI label | `Label`; display metadata, not an LLM parameter |
| Personal token | Required for a new connection; blank on an edit reuses its previous credential; trimmed, no CR/LF, at most 16,384 bytes | Encrypted credential; used in `Authorization: Bearer`; never included in `publicAI` |
| Analysis model | `assistance-model` by default; dropdown and server allow only `assistance-model` or `developer-model` | `Model`; outgoing `model` for analysis |
| Suggested code model | Advanced control, default `developer-model`; same two-value allowlist | `EnterpriseDevModel`; selected by Studio's developer transport after separate permission verification |
| Reasoning effort | Advanced dropdown: `low`, `medium`, `high`, `xhigh`, `max`, `xmax`; omitted/empty becomes `medium`; case-sensitive server validation | `EnterpriseReasoning`; ordinary enterprise chat sends `reasoning_effort` |
| Thinking | Advanced checkbox; unset/omitted defaults to false | `EnterpriseThinking`; ordinary enterprise chat always sends `enable_thinking` as a boolean |
| Response timeout, seconds | Advanced numeric input, UI min 60/max 300; server accepts integers 60–300; zero/omitted becomes 300 | `EnterpriseTimeout`; HTTP-client deadline, not a JSON LLM parameter |
| Standard SSE streaming | Advanced checkbox; unset/omitted defaults to false | `EnterpriseStreaming`; ordinary chat sends `stream`; when true also `stream_options: {include_usage: true}` |

Both model fields can locally select either alias. Their labels and defaults do not enforce a fixed analysis/developer pairing. Thinking and reasoning are independent controls: the local validator imposes no combination constraints. These are local facts, not confirmation of all provider combinations. The browser only explicitly checks that a new connection has a token before posting; the server enforces the model/reasoning/timeout constraints. [UI and validation](../../source/ai_enterprise_handlers.go).

Saving sends the complete settings object through `/api/ai/enterprise`; it first performs an actual short analysis-model request and separately tries the developer model. Failed analysis verification prevents replacement of a working connection. Failed developer verification does not invalidate a working analysis connection. A successful save makes the connection the user's default and returns separate verification flags. **The save action has a provider-call side effect**, even when editing only a setting. A nonempty text response is the success condition; this does not establish that the server honored every parameter. [Save/probe handlers](../../source/ai_enterprise_handlers.go).

There is no PAA enterprise control, saved field or ordinary enterprise wire mapping here for output-token maximum, temperature, top-p, seed, stop sequences, repetition penalties or a separate thinking-token allowance. No arbitrary JSON settings editor is implemented in this form. This bounded code finding says nothing about whether AIFA's own panel offers them. [Input schema](../../source/ai_enterprise_handlers.go), [UI](../../source/web/enterprise_ui.js), [adapter](../../source/ai_compatible.go).

## Actual request paths and exceptions

| Path | Effective behavior | Evidence |
| --- | --- | --- |
| Ordinary analysis / compatible enterprise chat | Sends saved thinking, reasoning and streaming; uses saved timeout. Constructs system/user messages; passes `response_format` when supplied. Adds user/session/request tracking headers. | [`compatibleChat`](../../source/ai_compatible.go) |
| Studio generation/review through the shared adapter | Carries the same per-connection settings envelope, with the appropriate analysis or separately verified developer model. A caller's `stream: true` does not override the connection preference in the adapter. | [`dsAITransport`, Studio callers](../../source/studio_ai_v170.go), [adapter](../../source/ai_compatible.go) |
| Save/retest connectivity probes | Explicitly overrides streaming to false and timeout to **30 seconds**; retains thinking and reasoning. The internal 64-token request allowance is dropped by enterprise transport. | [`enterpriseCheckModel`](../../source/ai_enterprise_handlers.go), [adapter](../../source/ai_compatible.go) |
| Analysis read-only tool question | Uses a separate direct HTTP implementation: fixed `stream: false`, `tool_choice: auto`, fixed **300-second** deadline per round; does **not** copy saved thinking/reasoning/streaming/timeout into its request. At most three rounds and four calls per response. | [`enterpriseToolDialogue`](../../source/ai_tools_v170.go) |
| Other providers | Their own transport/configuration; this enterprise settings form does not configure them. | [adapter branching](../../source/ai_compatible.go) |

Ordinary enterprise chat deliberately drops internal `max_output_tokens`. It sends neither that name nor `max_tokens`/`max_completion_tokens`. Non-enterprise compatible chat maps a positive allowance to `max_tokens`, capped at 8,000. The enterprise omission is explicitly guarded by an existing regression test. Thus callers' internal output allowances do not impose an AIFA cap today. [Adapter](../../source/ai_compatible.go), [`TestEnterpriseHeadersModelsAndUsage`](../../source/ai_enterprise_v1612_test.go), [feature 061 FR-004](../../specs/061-semantic-evidence-recovery/spec.md).

For saved UI values the HTTP timeout is 60–300 seconds. Lower-level transport accepts an envelope timeout from 15–900 seconds and clamps the effective ceiling to 300; out-of-range/unset envelope timeout falls back to 240 seconds. Therefore older/unset stored values do not necessarily have the same runtime deadline as newly saved default 300. Streaming uses the same total HTTP deadline. Its reader assembles a complete string before returning; this setting alone does not provide incremental browser text display. [Adapter](../../source/ai_compatible.go), [SSE reader](../../source/ai_stream_v170.go).

The adapter passes JSON Schema response format when requested, but skips enterprise `input_image` in this path. The historical UI's advertised image capability is therefore not evidence that PAA sends document images. Ordinary chat does not forward arbitrary `tools`/`tool_choice`; the separate tools path supplies a fixed read-only catalog. Provider capability, UI description and implemented transport behavior must be distinguished. [Adapter](../../source/ai_compatible.go), [tools](../../source/ai_tools_v170.go), [UI](../../source/web/enterprise_ui.js).

## Operational controls are separate from LLM settings

PAA's enterprise configuration response advertises one million combined context tokens, provider 110 requests/minute, local 100 requests/minute, three simultaneous requests and maximum timeout 300. These are constants/recorded provider claims, not live model discovery. Actual local enforcement includes per-user concurrency/rate limiting and a 2 MiB serialized request guard in ordinary chat; bytes are not a tokenizer count. [Capacity controls](../../source/ai_enterprise_capacity_v170.go), [`handleEnterpriseConfig`](../../source/ai_enterprise_handlers.go), [adapter](../../source/ai_compatible.go).

The built-in destination is the documented sandbox endpoint; a system operator can configure an HTTPS subdomain of `dotin.ir` with exactly `/v1/chat/completions` through `PAA_ENTERPRISE_ENDPOINT`. The settings form does not offer a free URL field. No actual environment value was read. The config response still marks production verification false and token expiry as awaiting SSO confirmation. [Endpoint policy](../../source/ai_enterprise_endpoint_v170.go), [configuration handler](../../source/ai_enterprise_handlers.go).

## What existing evidence does and does not establish

Inspected tests cover outgoing thinking=true/reasoning=high/stream=false, tracking headers, output-cap omission, user isolation, failed replacement preserving old settings, developer-model selection and JSON Schema, and synthetic SSE parsing/usage. These were **read, not rerun**, and use a local mock rather than AIFA. They do not prove every reasoning level, live streaming compatibility or an effective provider cap. [Enterprise tests](../../source/ai_enterprise_v1612_test.go), [v1.7 tests](../../source/ai_v170_test.go).

[Historical v1.7 release notes](../history/quality/RELEASE_NOTES_v1_7_0_FA.md) attribute multiple capabilities and context/rate values to the company AI team's answers, while explicitly retaining real-environment acceptance and max-token field confirmation as open work. That provenance is stronger than guessing from an OpenAI-compatible endpoint, but is still a historical local record, not today's authenticated settings schema. This code audit found no implemented AIFA LLM Settings discovery endpoint or remotely fetched settings contract; model options are hard-coded, and probes use short chat requests rather than `/models`. [Enterprise model definitions](../../source/ai_enterprise.go), [probes](../../source/ai_enterprise_handlers.go).

To answer what the separate AIFA **LLM Settings** page offers exactly, the missing authoritative artifact is that page's current accessible documentation or schema (including model-specific defaults, bounds, and override precedence). The coordinator is investigating the supplied document and official documentation access separately. This audit makes no new claim about those external contents and supplies no guessed endpoint. Confirm the output-limit field and whether reasoning counts within it before changing PAA's wire request.
