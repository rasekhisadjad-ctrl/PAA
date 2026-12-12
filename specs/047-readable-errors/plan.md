# Plan

Reuse shared error formatting, classify the observed failure before branching to a localized user message, and validate both release variants and locales.

2026-12-12 corrective maintenance: use the same Go and JavaScript classifiers for disk-full failures observed during export. No new recovery endpoint, automatic deletion or persistence changes. Validate both locales and path redaction; compiler-based checks remain required before release. Only the maintained product is in scope.
