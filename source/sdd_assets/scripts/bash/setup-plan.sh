#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../../.."
feature="$(python3 -c 'import json;print(json.load(open(".specify/feature.json"))["feature_dir"])')"
for f in research.md data-model.md quickstart.md; do test -f "$feature/$f" || printf '# %s\n\n[Evidence pending]\n' "$f" > "$feature/$f"; done
