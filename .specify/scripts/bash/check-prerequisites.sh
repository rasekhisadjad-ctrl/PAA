#!/usr/bin/env bash
# PAA adapter for upstream Spec Kit prerequisite output; never mutates a feature.
set -euo pipefail
root="$(cd "$(dirname "$0")/../../.." && pwd)"
python3 - "$root" "$@" <<'PY'
import json,sys
from pathlib import Path
root=Path(sys.argv[1]);args=sys.argv[2:]
known={'--json','--require-spec','--require-tasks','--include-tasks','--paths-only','--help','-h'}
if set(args)-known:sys.exit('Unknown arguments: '+str(set(args)-known))
if '--help' in args or '-h' in args:
 print('check-prerequisites.sh [--json] [--require-spec] [--require-tasks] [--include-tasks] [--paths-only]');sys.exit()
config=json.loads((root/'.specify/feature.json').read_text());feature=(root/config['feature_dir']).resolve()
if not feature.is_relative_to(root.resolve()/'specs'):sys.exit('Unsafe feature_dir')
need=[root/'.specify/memory/constitution.md',feature/'plan.md']
if '--require-spec' in args:need.append(feature/'spec.md')
if '--require-tasks' in args:need.append(feature/'tasks.md')
for p in need:
 if not p.is_file():sys.exit('Missing required file: '+str(p))
docs=[n for n in ['research.md','data-model.md','contracts/','quickstart.md'] if (feature/n).exists()]
if '--include-tasks' in args and (feature/'tasks.md').exists():docs.append('tasks.md')
out={'FEATURE_DIR':str(feature),'AVAILABLE_DOCS':docs}
if '--paths-only' in args:out={'REPO_ROOT':str(root.resolve()),'BRANCH':feature.name,'FEATURE_DIR':str(feature),'FEATURE_SPEC':str(feature/'spec.md'),'IMPL_PLAN':str(feature/'plan.md'),'TASKS':str(feature/'tasks.md')}
print(json.dumps(out) if '--json' in args else '\n'.join(f'{k}: {v}' for k,v in out.items()))
PY
