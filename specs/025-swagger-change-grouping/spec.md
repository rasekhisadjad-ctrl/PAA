# Swagger change grouping

- **FR-001** Reports and history count unique changes. A complete added or removed schema branch is counted once for a given operation. Descendants remain available in an expanded view. Unrelated fields, methods and response contexts remain distinct.
- **FR-002** The default and expanded modes must match across summary, paged details and downloads. Stored reports retain their original evidence.
- **FR-003** A bounded schema walk must be deterministic and never present a missing field as added or removed when the side presumed missing was truncated. An incomplete comparison must be identified.
