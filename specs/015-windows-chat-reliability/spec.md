# Version 2.0.1

Both normal and SDD variants. Attachment limits and app-server feature support apply.

- **FR-001** Start Codex without a Windows console and require compatible sandbox readiness before accepting messages.
- **FR-002** Display an actionable setup state and keep drafts intact when the Windows sandbox is not ready.
- **FR-003** Recover from plugin catalogue delays with a bounded installed-only fallback and actionable errors.
- **FR-004** Use icon-only composer actions, Ctrl+Space resource selection and browser image conversion.


## Patch 2.0.2 acceptance

Given that Codex returns `updateRequired`, the panel allows the user to start elevated sandbox setup. While setup is pending, it shows progress and prevents duplicate setup. If readiness becomes `ready`, it confirms that the user can send their message. If setup fails, it preserves the existing retry and error details.
