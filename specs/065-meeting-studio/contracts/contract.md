# Meeting studio

During local initialization GET / shows elapsed time and a fixed stage label. Health returns 503 until the real routes are ready. Other API requests remain unavailable. A duplicate launch may reuse only a matching PAA version. Background startup never opens a browser. Keep the profile authoritative even when legacy media exist.

Start is a deliberate action with visible destination. Budget -1 means no room spending limit. An explicitly selected audience always wins. Only an authorized host may add a new advisor or approve a write. Notifications expose authorized results to the owner only.

Accepting a call opens a separate private room using the configured model and the named advisor. The host sees the destination first. The opening question uses at most 3200 characters of the approved document plus the selected room source. No microphone capture starts automatically.

Only a Swagger-scope group may share the active team contract. Download requires existing authenticated team access. The model receives a bounded method/path sample with no raw files or examples. Never broaden a private conversation or explicit audience.

GET /api/meetings/sources?analysisId=N returns safe labels with opaque references after authorization. Bind the selected subset on room creation. Reject stale or forged references. POST /api/meetings/transcribe receives bounded mono PCM at 16 kHz after microphone activation. Use an operator-supplied multilingual model, local process, deadline and temporary-file cleanup.

Optional local video adapter. With explicitly selected server video and a configured renderer, call the operator-owned executable with positional arguments consisting of a known advisor key, a WAV path and a destination WebM path. It must mux the rendered animation and original speech into one playable WebM. Do not send images, credentials, transcripts or host camera frames to the renderer. Fall back to the original WAV on rendering failure.

GET /api/meetings/sources?swaggerTeam=N lists method and path labels for the authorized active team version. A room with operation picks must use only those operation labels as contract evidence. Revalidate the active version before every turn. Peers may discuss shared results. Direct excerpts are filtered by specialty, not a separate user permission boundary.

An invite with answerNow=true must match a pending proposal and an idle, open, non-private room. Schedule exactly one specialist, without manufacturing a host message. A plain invite never grants a paid turn. Record requester, turn, target, reason and outcome. Skip raw pre-join turns in subsequent prompts. Preserve the existing optimistic revision and per-turn budget checks.

Use one playback queue per room. Speech completion or explicit cancellation releases each item. Browser boundary offsets refer to the current utterance. When word timings are unavailable show bounded phrases and label estimated timing in acceptance notes. Never utter control tags or indexed citation markers. Playback errors must not block later speakers. Hidden pages and stale responses cannot restart playback or reopen a device.

Lobby device checks require a separate user action per device. Do not send microphone samples, camera frames, host profile or meeting content. A playback test uses a fixed synthetic phrase and an existing advisor key only. Prefer installed language-matched local voices in automatic mode. A server sample may use the existing authenticated voice route. No AI or room creation request is allowed. Report signal and playback separately from human quality assessment.

The host can grant or revoke one admission and one metered reply per absent specialist in a group room. No grant is implicit. Model text cannot set the policy. Only a new proposal in an open group discussion may use the grant, once the speakers finish. Private rooms, polls, challenges, named turns and pending host questions are excluded. Explicit grant does not authorize editing documents or sharing additional sources.

Optional historical Swagger selection binds references to team, version and selected data. Check both versions for a recorded comparison. Do not send raw payloads or credentials. Reject invalid, stale or cross-team selections. The existing active-only path must retain its drift checks.

An optional local Persian VITS engine uses an operator-configured interpreter and licensed model directory. Only local safetensors weights may load. No model download, shell invocation or remote speech request. The worker receives a bounded utterance and temporary output destination via stdin and returns numeric timing only. X-PAA-Word-Ms contains monotonic word onsets in original word order if supported. Captions keep original spelling. Existing physical and licensing gates remain.

GET and PUT /api/meetings/schedule read or replace one host and workspace policy. Use teamId, daily, at (HH:MM Tehran), incidents, locale, connectionId, model and budget. Both switches default off. Require a valid workspace session and recheck evidence and provider on each turn. No raw failure strings. Autonomous group creation uses autonomous=true. Only successful draft minutes end the discussion.

Use still portraits only. Never inspect host images or camera frames. WAV captions follow playback. Windows voice setup must be explicit, validate fixed public assets, and never send meeting data to download services. A failed voice must leave text usable.

An explicit workspace selection aggregates only authorized runs, with membership checks on every read. No implicit widening of team scope. Daily includes the twelve virtual roles. A handoff respects the addressed subset. An explanation for a named listener goes to another speaker. Only approved meeting documents can be attached to minutes.

Assign distinct available language-matching local voices to the current roster before reuse, respecting explicit choices. Show the effective voice and any shortage. Do not fetch remote browser voices.

Repeated restore must keep draft input and the original room. If PAA speech fails before playback, try one installed, language-matched local voice. A failed browser voice must not recursively restart the same engine. Cancel on hide or close. Show a proposed attachment when it arrives and require host approval. Preserve literal text in user messages and approved documents.

For a pending peer answer, reserve the latest eligible turn from the requester before old decisions. Preserve the question ending within a bounded UTF-8 excerpt, the full host question and the member admission cutoff. A rejected routing directive must not trigger a different recipient through inference. Never infer a handoff in voting, independent review or a private room.

POST /api/meetings/voice/setup remains authenticated and loopback-only. Accept application/x-ndjson to receive bounded stage records, file and total counts, bytes, then ready or a safe error code. Do not expose paths, credentials, exception text or redirect URLs. Keep legacy JSON for other clients. Disconnect cancels the request. Retain only verified complete files. Retry reuses verified files. A progress indicator must not claim success before verification. Unknown totals or rates remain indeterminate.

### FR-011

The per-user meeting setting requireHostEnd defaults to false for compatibility. If set, minutes drain the automatic queue but only an explicit host finish closes the room. GET export with scope=transcript returns a read-only snapshot, including speaker names, draft minutes and actions. Omitted scope retains document approval. Use local audio only. Enterprise content must stay on the selected enterprise connection.

### FR-012

POST /api/meetings/voice accepts the same payload. Select only fixed locale-specific pairs with matching size and digest. Use the existing authenticated scope, local rendering and temporary output. Never start a download during synthesis. An unavailable model may prompt setup. Other failures must not trigger installation. Allow explicit re-play after an autoplay restriction.

T028. Prefer explicit Whisper configuration. Otherwise permit only a verified offline runtime and model under the application directory. Capture requires a user gesture and explicit selection of server recognition. Keep transcripts as unsent drafts. A compact microphone action must show the editor. Distinguish mute from stopping capture. Never install on first use or send audio to a third party.

T028 language selection. On Windows, read the dedicated Persian model and verified runtime from dictation/fa for fa and the small multilingual pack from dictation for en. Do not silently use the lower accuracy multilingual decoder for Persian. Keep explicit server configuration compatible.

T030 updates FR-013. On loopback Windows only, authenticated POST /api/meetings/voice/setup with install true and locale fa or en defaults to output. An explicit dictation true selects the pinned input runtime and matching model. Both use the same progress stream, checksums, cancellation, retry and private user cache. No recording goes to a download host. Installing never starts recording or sends a transcript. Legacy portable files and explicit server configuration remain supported.

### FR-016

An action may have an exact present advisor key (`ownerRole`), otherwise it is manual. POST /api/meetings/{room} with action=execute, target=action ID, consent=true and current revision requests exactly one read-only review of the stored action and bounded authorized source. Require an idle non-archived room, an open action without a review draft, a current session and source, and the same selected connection and budget. No model call for a free-text owner, missing evidence, declined consent, stale revision, or already reviewed action. The existing model response is stored as `reviewDraft` and `reviewedAt`; `done` remains false and `status` is `in_progress`. The human may explicitly complete or reopen. Model text never invokes a tool, modifies a source, or confirms work. No implicit billing, retries or scheduling. The next daily copies the latest eligible matching non-private room's open rows and their status without modifying older snapshots. A prior extra report or different workspace-wide team set must not broaden disclosure. Only bounded role-relevant carried action context reaches the model; exports distinguish AI drafts and host evidence.

Daily carry-over uses the original start time, not edit order; archiving a daily hides it from active history but does not erase action continuity. Legacy start-less rows are fallback only. An in-flight specialist review appears as processing to other tabs and the existing scoped `stop` action cancels it. Interrupted review does not confirm the action or save a completed draft.

A meeting can be created with `followUp`, the ID of an accessible non-private room in the current workspace. The server resolves the latest eligible linked room, checks its source, and inherits its room model, roles, title and source selection. A follow-up never accepts independent source selectors from the same request. It starts without an automatic model call. Open actions keep their originating IDs, and a bounded list of completed actions with recorded evidence is available as read-only history. Model participants get only the commitments assigned to their own role, or a bounded summary when preparing minutes. The browser temporarily exposes text interaction and document exports only; it performs no meeting audio, camera or voice setup calls.
