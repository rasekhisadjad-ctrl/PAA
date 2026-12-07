"""Refresh the reviewed trace inventory; never called automatically by CI."""
from pathlib import Path
import argparse, json, hashlib, datetime
parser=argparse.ArgumentParser();parser.add_argument('--reason',required=True);args=parser.parse_args()
if len(args.reason.strip())<12:parser.error('Provide a meaningful review reason')
root=Path(__file__).resolve().parents[1]
paths={'.specify/memory/constitution.md','.specify/feature.json','scripts/validate_sdd.py','scripts/test_validate_sdd.py','.github/workflows/sdd-quality.yml'}
for feature in (root/'specs').iterdir():
 if not feature.is_dir():continue
 trace=json.loads((feature/'traceability.json').read_text())
 for row in trace['requirements']:
  paths.update(row['code'])
  for test in row['tests']:
   hits=[p for p in (root/'source').glob('*_test.go') if 'func '+test+'(' in p.read_text()]
   if len(hits)!=1:raise ValueError('Missing/ambiguous test '+test)
   paths.add(str(hits[0].relative_to(root)))
 for name in ['spec.md','plan.md','tasks.md','traceability.json','checklists/requirements.md']:
  paths.add(str((feature/name).relative_to(root)))
 for contract in (feature/'contracts').rglob('*'):
  if contract.is_file():paths.add(str(contract.relative_to(root)))
# Include runtime publication paths even when only called indirectly by a traced method.
paths.update(str(p.relative_to(root)) for p in (root/'source').glob('sdd*.go'))
out={'reason':args.reason,'reviewedAt':datetime.datetime.now(datetime.timezone.utc).isoformat(),'filesSha256':{path:hashlib.sha256((root/path).read_bytes()).hexdigest() for path in sorted(paths)}}
(root/'specs/sdd-audit.json').write_text(json.dumps(out,indent=2,ensure_ascii=False)+'\n')
print('Updated reviewed SDD audit:',len(paths),'files')
