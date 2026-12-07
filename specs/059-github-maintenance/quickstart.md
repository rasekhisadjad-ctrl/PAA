# Maintenance quickstart

From the repository root run `python scripts/test_audit_hashes.py`, then after
reviewing changes refresh the current inventory with a meaningful reason and run
`python scripts/validate_sdd.py` and `python scripts/test_validate_sdd.py`.
Refresh is a deliberate review action, never a startup, CI or login hook.
