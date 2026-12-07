# Contracts
Send returns a structured SANDBOX_SETUP_REQUIRED status before persisting a blocked message. Plugin list can return a partial installed-only result when market lookup fails.

For the Codex legacy Windows sandbox, `updateRequired` requires `windowsSandbox/setupStart`. It is a setup action, with no inference about an OS or Codex version mismatch. The send endpoint still requires `ready`.
