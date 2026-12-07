# Maintenance contract

Hash policy sha256-text-lf-v1 replaces CRLF with LF only for the explicit text
extension/name allowlist. It does not strip whitespace, rewrite Unicode, remove
BOMs or change binary bytes. Unknown policies fail closed. Legacy unversioned
inventories retain raw-byte interpretation. Pinned upstream checksums stay raw.
Python test references resolve inside the repository to real unittest methods.
Validation exits zero only after every gate succeeds; refresh requires a reason.
