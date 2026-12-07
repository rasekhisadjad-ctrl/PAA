#!/usr/bin/env bash
set -euo pipefail
project_root(){ cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd; }
feature_dir(){ python3 -c 'import json;print(json.load(open(".specify/feature.json"))["feature_dir"])'; }
