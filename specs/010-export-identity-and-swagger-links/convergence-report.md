# Convergence report

Both branches passed the full Go test suite, Go vet, and Windows x64 cross-build. The SDD package passed structural validation. Chromium exercised the bundled Vazirmatn font on sign-in, the export chooser and its cancel path, Swagger links, and the removed analysis game. Generated analysis and service HTML were rendered in Chromium and inspected. Export integration exercised Word, PDF and ZIP. The generated PDF contained embedded Vazirmatn. Desktop Windows and Word rendering were outside the available test environment.


## Adoption audit — 2026-11-19

Requirements and acceptance are in spec.md; exact requirement/task/code/test references are in traceability.json. Original construction was not established as fully spec-first. Runtime consistency corrections are feature 012. Local regression is recorded in 012/evidence; browser/native/live acceptance must not be inferred from Go tests. No database schema change is introduced by this audit.
