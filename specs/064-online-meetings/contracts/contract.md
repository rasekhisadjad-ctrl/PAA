# Interface and compatibility

GET/PUT /api/meetings/settings accepts connectionId, model and optional jobTitle. GET/POST /api/meetings lists or creates. GET/POST /api/meetings/{room} reads a record or advances the supplied revision. Host messages, role responses, decisions and minutes are distinct. No external development actions.

Create optionally takes scope (team, swagger, models, daily), teamId and budget (4000–100000, default 24000). Scoped inputs exclude analysisId. The daily date is fixed at creation. Actions invite(target) and budget(budget) require the current revision. Membership never changes an in-flight round. Usage and estimatedTokens are separate. A budget pause (409) keeps the next speaker pending.
