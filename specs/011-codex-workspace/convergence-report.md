# Convergence report

Both branches implement the additive assistant with isolated Codex homes, independent SQLite persistence, typed resource search, optimistic analysis edits, regeneration of derived artifacts, existing development API operations, reporting-only SQL and MCP configuration. A Windows runtime installer pins the official Codex 0.170.0 package and its published SHA-256.

Executed checks include full Go regression, assistant race detection, Go vet, Windows x64 cross-compilation, Chromium desktop/mobile and keyboard flows, query execution budget, unauthorized resources, edit conflicts, output generation and conversation backup. A real Codex initialize/account-read succeeded against an empty private profile. Real sandbox thread creation is unverified because the host disallows the bwrap/NETLINK setup. A controlled subprocess exercised turn start, dynamic SQL tool response, assistant deltas, persisted history and duplicate request handling.

Remaining acceptance requires live user authentication and inference, real GitHub/Figma permissions and OAuth, Windows credential-store integration, and native sandbox execution on the target machine. These are disclosed in release notes and must not be described as passed. Official product feature parity depends on runtime capabilities, account and host environment.
