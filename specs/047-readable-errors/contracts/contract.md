# Diagnostic contract

API errors can provide an issue code alongside the sanitized detail. Analysis results and technical logs expose known diagnostic codes and HTTP status instead of raw transport strings. Existing structured validation and retry behavior is retained.

STORAGE_FULL takes precedence when an error contains `There is not enough space on the disk`, `The disk is full`, or `no space left on device`. Only the code is exported; file paths are not. Existing failure state and persisted analysis are preserved. Freeing space does not imply completion of interrupted AI work.
