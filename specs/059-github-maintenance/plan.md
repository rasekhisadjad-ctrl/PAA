# Implementation plan

Use the existing Go/SQLite/embedded web architecture. First repair portability
of inventory hashing and Python gates. Then deliver documentation, deterministic
tooling, CI and release preparation as successive reviewable branches. Preserve
history and historical evidence, use one active product, and leave merges and
final publication to the owner. Never regenerate hashes to conceal a mismatch.

The inventory adopts `sha256-text-lf-v1`; its explicit text extension allowlist
is shared by validation and refresh. Binary and pinned provenance hashes remain
raw SHA-256. UTF-8 file I/O and native Windows prerequisites remove implicit host
locale/Bash dependencies. Python trace IDs are `path.py::Class.test_method`.

Test order: failing newline regression; portability unit tests; valid baseline;
negative gate mutations; existing Go and JavaScript tests; clean-checkout build;
Linux/browser CI. Evidence records unavailable tools and unexecuted acceptance.
