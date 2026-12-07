# Verify and use

1. Back up existing installation using its backup menu; preserve data and secrets. Replace application files only.
2. Start Windows executable; existing data opens without schema migration.
3. On an authorized completed analysis, propose a field change in conversation and apply it. Open document and download SDD; inspect specs/001-analysis-ID/contracts/source-contracts.json and revision-input.json.
4. Change Review status then download again: fingerprint and gates must change. Reject outside workspace access.
5. In Dev Studio, edit a source file and download SDD; implementation hash must match and target acceptance must still be pending.
6. Developer: python3 scripts/validate_sdd.py; bash .specify/scripts/bash/check-prerequisites.sh --json --require-spec --require-tasks --include-tasks; cd source; go test ./...; go vet ./...; go test -race -run 'TestSDD|TestAssistantEdit' ./...; cross-build Windows as recorded in evidence.
7. Never equate local fixture tests with real production BRDP build, native Windows launch, or live AI/OAuth acceptance.
