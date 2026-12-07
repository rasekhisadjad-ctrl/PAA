# Research and observed baseline

Baseline commit: bdeb3c3df591b4c66c50072fe3df5e2aaf6e6a8c.
Local annotated tag: migration/github-baseline-2026-12-07 (not a verified release).
The first GitHub CI run 47800423770 failed on RESET_LOCAL_DATA.cmd inventory
hashing. Local inventory matches all 563 working-tree files; committed blobs of
RESET_LOCAL_DATA.cmd, RUN_DIAGNOSTICS.cmd and STOP_PRODUCT_ANALYSIS_AGENT.cmd
have different raw hashes because Git converted CRLF to LF. The reset script
has identical normalized text. The validator also uses locale-dependent reads,
requires `bash`, and negative tests call `python3` without proving the baseline.
Go is absent locally; installed Node is 18.12.1 and Python is 3.10.6. Official Go
1.27.4 metadata was retrieved, but archive downloads initially returned 404/403.
Missing tools are not successful checks. Historical Legacy source is absent.
