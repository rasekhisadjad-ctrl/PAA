#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/../../.." && pwd)";cd "$root"
feature="${1:?use 001-feature-name}";
[[ "$feature" =~ ^[0-9]{3}-[a-z0-9-]{3,80}$ ]] || { echo 'Invalid feature name' >&2;exit 1;}
test ! -e "specs/$feature" || { echo 'Already exists' >&2; exit 1;}
mkdir -p "specs/$feature/contracts" "specs/$feature/checklists"
cp .specify/templates/spec-template.md "specs/$feature/spec.md"
cp .specify/templates/plan-template.md "specs/$feature/plan.md"
cp .specify/templates/tasks-template.md "specs/$feature/tasks.md"
cp .specify/templates/checklist-template.md "specs/$feature/checklists/requirements.md"
python3 - "$feature" <<'PY2'
import json,sys
open('.specify/feature.json','w').write(json.dumps({'feature_dir':'specs/'+sys.argv[1]},indent=2)+'\n')
PY2
