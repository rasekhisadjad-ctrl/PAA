"""Versioned hashing for reviewed source; release/upstream hashes remain raw."""
import hashlib
from pathlib import Path

HASH_POLICY = 'sha256-text-lf-v1'
TEXT_SUFFIXES = {'.md', '.go', '.py', '.ps1', '.sh', '.cmd', '.bat', '.json', '.jsonl',
                 '.yml', '.yaml', '.toml', '.txt', '.js', '.cjs', '.css', '.html', '.sql', '.mod'}
TEXT_NAMES = {'AGENTS.md', 'LICENSE', 'VERSION', '.gitattributes', '.gitignore', '.editorconfig'}


def digest_bytes(name, data, policy=HASH_POLICY):
    if policy not in (HASH_POLICY, 'raw-sha256'):
        raise ValueError('Unsupported audit hash policy: ' + policy)
    path = Path(name)
    if policy == HASH_POLICY and (path.suffix.lower() in TEXT_SUFFIXES or path.name in TEXT_NAMES):
        data = data.replace(b'\r\n', b'\n')
    return hashlib.sha256(data).hexdigest()


def digest_file(path, policy=HASH_POLICY):
    return digest_bytes(str(path), Path(path).read_bytes(), policy)
