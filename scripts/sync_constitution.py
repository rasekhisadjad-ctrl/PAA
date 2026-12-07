from pathlib import Path
import shutil
p = Path(__file__).resolve().parents[1]
source = p / '.specify'
embed = p / 'source/sdd_assets'
(embed / 'constitution.md').write_bytes((source / 'memory/constitution.md').read_bytes())
for branch in ('templates', 'scripts/bash', 'scripts/powershell', 'templates/commands'):
    target = embed / branch
    target.mkdir(parents=True, exist_ok=True)
    for file in target.iterdir():
        if file.is_file():
            file.unlink()
    for file in (source / branch).iterdir():
        if file.is_file():
            shutil.copyfile(file, target / file.name)
print('Runtime Spec Kit constitution, templates and scripts synced.')
