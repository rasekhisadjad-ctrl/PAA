# Interface and compatibility

GET/PUT /api/meetings/settings accepts connectionId, model and optional jobTitle. GET/POST /api/meetings lists or creates. GET/POST /api/meetings/{room} reads a record or advances the supplied revision. Host messages, role responses, decisions and minutes are distinct. No external development actions.

Create optionally takes scope (team, swagger, models, daily), teamId and budget (4000–100000, default 24000). Scoped inputs exclude analysisId. The daily date is fixed at creation. Actions invite(target) and budget(budget) require the current revision. Membership never changes an in-flight round. Usage and estimatedTokens are separate. A budget pause (409) keeps the next speaker pending.

Room operations carry revision and locale. ask accepts ordered roles or a single target, vote records advisory opinions. answer releases a host question. task and complete track actions. propose stages a preview, reject discards it and approve requires the exact draft nonce. GET /api/meetings/{room}/export?format=md|docx|pdf&style=dotin|system returns approved content only. background starts pending turns, stop interrupts only the current owner.

Each advisory ballot retains its 1-based host question turn across rounds. Invalid or missing control lines never count as a vote. Reading a transcript for download rechecks room access and revision. Analysis review creation requires an exact pending proposal and produces a single OPEN review, never a resolved decision.

GET /api/meetings/{room}/evidence?turn=N returns the role-filtered excerpt for that 1-based model turn only after revalidating its source fingerprint and workspace. A stale, absent or unbound turn fails closed. Citation markers [collection:index] use zero-based indexes into the excerpt and do not authorize any additional lookup.

GET /api/meetings/{room}/reviews lists editable OPEN meeting questions on the attached analysis for authorized editors. A reviewEdit proposal takes reviewRef, a snapshot digest of the selected review, and returns its before text. Approval checks both the analysis fingerprint and the pending question under the write lock. It changes only the title and question. A resolved or modified review requires a fresh selection.

A successful workspace change or logout cancels in-flight meeting generation for that session, including a switch away and back within one polling interval. Invalid selections and selecting the current workspace do not cancel. A transient provider error leaves the same speaker pending, with no paid retry until the host resumes. GET /api/meetings/{room}/status returns only working, revision and workerNote for the authorized room. Temporary polling failures must not clear the completion notification. Full encrypted backup recovery restores pending turns as idle.

Dictation handles all changed speech results. Interim text stays in captions. Each final segment enters the editable composer once and is never sent automatically. Ignore late events from ended or hidden sessions. Playback accepts only local voices matching the selected language and stops when the room is hidden.

Between rounds, removeMember(target) removes one present advisor without deleting their past statements. The last advisor, private rooms, a pending speaker and a host question are protected. Follow-up questions stay within the addressed subset or go to the host. An ordinary round costs up to one initial call per recipient plus two follow-ups. A multi-person debate has two initial passes. A vote has no extra calls. Under sustained frame pressure the stage may lower its motion tier without changing the conversation.
