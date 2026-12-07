"""Refresh the reviewed trace inventory; never called automatically by CI."""
from pathlib import Path
import argparse, json, hashlib, datetime
from audit_hashes import HASH_POLICY, digest_file
parser=argparse.ArgumentParser();parser.add_argument('--reason',required=True);args=parser.parse_args()
if len(args.reason.strip())<12:parser.error('Provide a meaningful review reason')
root=Path(__file__).resolve().parents[1]
paths={'.specify/memory/constitution.md','.specify/feature.json','AGENTS.md','scripts/validate_sdd.py','scripts/test_validate_sdd.py','scripts/audit_hashes.py','scripts/test_audit_hashes.py','.gitattributes','.github/workflows/sdd-quality.yml'}
test_sources = [(p,p.read_text(encoding='utf-8')) for p in (root/'source').glob('*_test.go')]
for feature in (root/'specs').iterdir():
 if not feature.is_dir():continue
 trace=json.loads((feature/'traceability.json').read_text(encoding='utf-8'))
 for row in trace['requirements']:
  paths.update(row['code'])
  for test in row['tests']:
   if '::' in test:
    paths.add(test.split('::',1)[0]);continue
   hits=[p for p,body in test_sources if 'func '+test+'(' in body]
   if len(hits)!=1:raise ValueError('Missing/ambiguous test '+test)
   paths.add(hits[0].relative_to(root).as_posix())
 for name in ['spec.md','plan.md','tasks.md','traceability.json','checklists/requirements.md']:
  paths.add((feature/name).relative_to(root).as_posix())
 for contract in (feature/'contracts').rglob('*'):
  if contract.is_file():paths.add(contract.relative_to(root).as_posix())
# Include runtime publication paths even when only called indirectly by a traced method.
paths.update(p.relative_to(root).as_posix() for p in (root/'source').glob('sdd*.go'))
out={'hashPolicy':HASH_POLICY,'reason':args.reason,'reviewedAt':datetime.datetime.now(datetime.timezone.utc).isoformat(),'filesSha256':{path:digest_file(root/path) for path in sorted(paths)}}
(root/'specs/sdd-audit.json').write_text(json.dumps(out,indent=2,ensure_ascii=False)+'\n',encoding='utf-8',newline='\n')
print('Updated reviewed SDD audit:',len(paths),'files')
