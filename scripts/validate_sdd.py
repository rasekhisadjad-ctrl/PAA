from pathlib import Path
import sys
import ast, json, os, re, hashlib, subprocess
from audit_hashes import digest_file
root=Path(__file__).resolve().parents[1]
required=['.specify/memory/constitution.md','.specify/feature.json','.specify/templates/spec-template.md','.specify/templates/plan-template.md','.specify/templates/tasks-template.md','.specify/templates/checklist-template.md','.specify/scripts/powershell/check-prerequisites.ps1','.specify/scripts/bash/check-prerequisites.sh','AGENTS.md','source/sdd_runtime_v110.go','source/sdd_assets/constitution.md']
for f in required:
 assert (root/f).is_file(),f'Missing {f}'
assert (root/'.specify/memory/constitution.md').read_bytes()==(root/'source/sdd_assets/constitution.md').read_bytes(),'Constitution drift: run scripts/sync_constitution.py'
for branch in ('templates', 'scripts/bash', 'scripts/powershell', 'templates/commands'):
 source = root/'.specify'/branch
 embedded = root/'source/sdd_assets'/branch
 for original in source.iterdir():
  if original.is_file():
   assert (embedded/original.name).is_file(), f'Missing runtime SDD asset: {branch}/{original.name}'
   assert original.read_bytes() == (embedded/original.name).read_bytes(), f'SDD asset drift: {branch}/{original.name}'
 assert {p.name for p in source.iterdir() if p.is_file()} == {p.name for p in embedded.iterdir() if p.is_file()}, f'Unexpected runtime SDD asset in {branch}'
for d in sorted((root/'specs').iterdir()):
 if not d.is_dir():continue
 for f in ('spec.md','plan.md','tasks.md','research.md','data-model.md','quickstart.md','checklists/requirements.md','contracts/contract.md','convergence-report.md'):
  assert (d/f).is_file(),f'{d.name}: missing {f}'
 for f in d.rglob('*.md'):
  assert f.stat().st_size>40,f'{f}: empty'
for skill in ('constitution','specify','clarify','plan','checklist','tasks','analyze','implement','converge'):
 assert (root/f'.github/skills/speckit.{skill}/SKILL.md').is_file(),skill
print('PAA Spec Kit structure validated:',sum(1 for p in (root/'specs').iterdir() if p.is_dir()),'features, 9 agent skills.')

# Semantics for the adopted baseline and corrective cycle, not presence-only checks.
active=json.loads((root/'.specify/feature.json').read_text(encoding='utf-8'))['feature_dir']
assert active==json.loads((root/'RELEASE_MANIFEST_CURRENT.json').read_text(encoding='utf-8'))['sddFeature'], 'Active feature drift'
alltests='\n'.join(p.read_text(encoding='utf-8') for p in (root/'source').glob('*_test.go'))
for feature in sorted((root/'specs').iterdir()):
 if not feature.is_dir():continue
 tracepath=feature/'traceability.json'
 if not tracepath.exists():
  raise AssertionError(f'{feature.name}: missing semantic trace')
 spec=(feature/'spec.md').read_text(encoding='utf-8');tasks=(feature/'tasks.md').read_text(encoding='utf-8')
 declared=set(re.findall(r'\*\*(FR-\d{3})\*\*',spec))
 rows=json.loads(tracepath.read_text(encoding='utf-8'))['requirements']
 mapped=[r['requirement'] for r in rows]
 assert declared and set(mapped)==declared and len(mapped)==len(set(mapped)), f'{feature.name}: incomplete/duplicate FR mapping'
 taskids=re.findall(r'^- \[.\] (T\d{3})\b',tasks,re.M)
 assert len(taskids)==len(set(taskids)), f'{feature.name}: duplicate task ID'
 for row in rows:
  assert row['task'] in taskids, f"Unknown task {row['task']}"
  taskline=next(line for line in tasks.splitlines() if re.match(r'^- \[.\] '+row['task']+r'\b',line))
  assert row['requirement'] in taskline, f"Task does not reference requirement {row['requirement']}"
  assert row['code'] and row['tests'], f"Unverified requirement {row['requirement']}"
  for file in row['code']:
   assert (root/file).is_file(), f'Missing implementation {file}'
  for test in row['tests']:
   if '::' in test:
    file, symbol = test.split('::', 1)
    testpath = (root/file).resolve()
    assert testpath.is_relative_to(root) and testpath.suffix == '.py', f'Unsafe Python test reference {test}'
    cls, method = symbol.split('.', 1)
    tree = ast.parse(testpath.read_text(encoding='utf-8'))
    assert method.startswith('test_') and any(isinstance(c, ast.ClassDef) and c.name == cls and any(isinstance(m, ast.FunctionDef) and m.name == method for m in c.body) for c in tree.body), f'Missing Python test {test}'
   else:
    assert re.search(r'func '+re.escape(test)+r'\(',alltests), f'Missing test {test}'
 assert 'NEEDS CLARIFICATION' not in spec, f'{feature.name}: unresolved product specification'
print('Requirement/task/code/test trace references validated.')
assistant=(root/'source/assistant_http.go').read_text(encoding='utf-8')
routes=set(re.findall(r'"((?:GET|POST|PATCH|PUT|DELETE) /api/assistant/[^"\n]+)"',assistant))
api=json.loads((root/'specs/023-tour-and-private-item-actions/contracts/openapi.json').read_text(encoding='utf-8'))
contract_routes={method.upper()+' '+path for path,ops in api['paths'].items() for method in ops}
assert routes==contract_routes, f'Assistant HTTP route contract drift: {routes ^ contract_routes}'
caps=(root/'source/assistant_contracts.go').read_text(encoding='utf-8')
caproutes=set(re.findall(r'"method": "([A-Z]+)", "path": "([^"\n]+)"',caps))
capcontract=json.loads((root/'specs/011-codex-workspace/contracts/tool-inventory.json').read_text(encoding='utf-8'))
assert caproutes=={(x['method'],x['path']) for x in capcontract['operations']}, 'Dynamic tool contract drift'
upstream=root/'docs/reference/spec-kit-upstream'
provenance=json.loads((upstream/'PROVENANCE.json').read_text(encoding='utf-8'))
for path,want in provenance['sha256'].items():
 assert hashlib.sha256((upstream/path).read_bytes()).hexdigest()==want, f'Pinned upstream reference changed: {path}'
if os.name == 'nt':
 command = ['powershell.exe', '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', str(root/'.specify/scripts/powershell/check-prerequisites.ps1'), '-Json', '-RequireSpec', '-RequireTasks', '-IncludeTasks']
else:
 command = ['bash',str(root/'.specify/scripts/bash/check-prerequisites.sh'),'--json','--require-spec','--require-tasks','--include-tasks']
req=subprocess.run(command,capture_output=True,text=True,encoding='utf-8')
assert req.returncode==0, req.stderr
assert Path(json.loads(req.stdout)['FEATURE_DIR']).resolve()==(root/active).resolve(), 'Prerequisite selected wrong feature'
print(f'All {len(routes)} assistant routes and active feature prerequisites validated.')
audit=json.loads((root/'specs/sdd-audit.json').read_text(encoding='utf-8'))
for path,want in audit['filesSha256'].items():
 assert digest_file(root/path, audit.get('hashPolicy', 'raw-sha256'))==want, f'Unreviewed SDD source/artifact drift: {path}; inspect change and refresh_sdd_audit.py with reason'
print('Reviewed source/spec/contract/test inventory hashes validated:',len(audit['filesSha256']))
