# Maintenance records

Reviewed inventory: hashPolicy, reason, reviewedAt, filesSha256. The versioned
policy distinguishes LF-normalized allowlisted text from raw binary bytes.
Trace reference: existing Go function name or path.py::Class.test_method.
Release records later add source commit, version, toolchain, files and checksums.
No persisted application record, SQLite schema or artifact path is changed.

Release manifest: version, sourceRevision, target, compiler, per-file raw
checksums, visual asset limitations and explicit acceptance boundary. Build and
native smoke evidence carry the exact binary hash. Check, build, smoke and scan
reports must name the same clean Git revision before packaging is allowed.
