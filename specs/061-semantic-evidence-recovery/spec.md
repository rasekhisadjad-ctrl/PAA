# Bounded evidence and adaptive semantic recovery

Requested by Sajad on 2026-12-14. New prospective feature; existing SQLite and pinned source versions remain compatible.

- **FR-001** Build a local, normalized document evidence index once per semantic pass. Select bounded, deduplicated source windows for service prompts with original line references, fair coverage across selected services and a labelled bounded fallback. Preserve the exhaustive document pass; retrieval is not evidence that omitted text is irrelevant.
- **FR-002** On transient semantic failure, attempt smaller document segments or individual service contracts. Persist successful child results and resume only pending children. Keep legacy root checkpoint keys and total counts stable. Never treat a partial root as complete or retry authorization/invalid JSON automatically.
- **FR-003** Remove nested transport retries from semantic requests. Each scheduled segment makes one transport attempt; recovery owns the bounded second pass. Record bounded aggregate request count, elapsed milliseconds, input payload bytes and last outcome for each root without source text, credentials or estimated billed tokens. Export only a numeric whitelist through the existing authorized technical log.
- **FR-004** Preserve existing provider output-budget behavior, reported token accounting, locale and theme behavior, pause/cancel handling and persisted analysis compatibility. Do not send an unverified enterprise cap parameter or install Context Mode. Provider cap activation remains deferred until the enterprise contract is verified.

Acceptance: synthetic transport failures, interrupted child recovery, Persian normalization, late evidence, payload bounds and technical-log privacy pass automated tests. No production AI calls or customer-data mutation is needed. Savings and timeout elimination are not guaranteed; bytes are not tokens.
