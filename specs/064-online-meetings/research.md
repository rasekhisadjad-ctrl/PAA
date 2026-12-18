# Scope and decisions

PAA 2.0.57 exposes authenticated AI connections and a provider transport. The general assistant appends a resource catalogue and can propose mutations, so the room uses a scoped input instead. The development team already has an agent and its integration is deferred.

The authenticated provider stream supplies usage and cancellation. The existing proposal publisher regenerates output artifacts and SDD with an optimistic second check. Local speech is opt-in. The browser only exposes speech boundaries on some voices. No cloud fallback.
