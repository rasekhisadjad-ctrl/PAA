# Plan

Reuse the bounded diff and grouping logic. For old events lazily load immutable snapshots of the exact source using the team/source namespace and saved version checksums. Share the revalidated projection across report readers.
