# Convergence

Exclusive in-flow screens replace the positioned chat overlays. The archive contains conversation listings and a top shortcut to the separate private view. Back navigation is explicit, including the standalone AI settings page. The chat composer requires a text or file draft. Retained attachments and text can be transferred from stored user or assistant messages. Email reset endpoints are disabled and the settings page is retired. The user snapshot holds only a recovery-code digest, and a successful reset revokes sessions and consumes the code.

Node tests cover exclusive surfaces, restoration, draft state and sidebar order. Go integration tests cover account recovery and replay, rejected legacy proof, and scoped private file transfer. PE x64 builds were verified. The local browser process could not start, so native visual QA and target VDI validation are still pending.
