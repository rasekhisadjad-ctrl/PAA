"""Check migration promises against real files and Git ignore behavior."""
import hashlib
import json
from pathlib import Path
import subprocess
import unittest

ROOT = Path(__file__).resolve().parents[1]


class LayoutTests(unittest.TestCase):
    def test_historical_documents_preserved(self):
        records = json.loads((ROOT/'docs/history/inventory.json').read_text(encoding='utf-8'))
        for record in records['documents']:
            data = (ROOT/record['current']).read_bytes()
            self.assertEqual(hashlib.sha256(data).hexdigest(), record['sha256'], record['current'])

    def test_local_files_ignored_but_fixtures_kept(self):
        for name in ['data/paa.db', '.env', 'runtime/bin/codex.exe', 'dist/app.zip', 'scripts/__pycache__/x.pyc']:
            r = subprocess.run(['git','check-ignore','--no-index',name],cwd=ROOT,capture_output=True)
            self.assertEqual(r.returncode,0,name)
        for name in ['source/testdata/example.json', 'source/web/example.woff', 'specs/059-github-maintenance/evidence/check.json']:
            r = subprocess.run(['git','check-ignore','--no-index',name],cwd=ROOT,capture_output=True)
            self.assertNotEqual(r.returncode,0,name)

    def test_live_document_links_resolve(self):
        import re
        for file in [ROOT/'README.md',ROOT/'WORKBOARD.md',ROOT/'docs/ANALYST_GUIDE_FA.md',ROOT/'docs/DEVELOPMENT.md']:
            for link in re.findall(r'\]\(([^)]+)\)',file.read_text(encoding='utf-8')):
                if '://' in link or link.startswith('#'):
                    continue
                self.assertTrue((file.parent/link.split('#')[0]).exists(),str(file)+': '+link)

    def test_required_runtime_assets_preserved(self):
        self.assertEqual((ROOT/'.specify/memory/constitution.md').read_bytes(),
                         (ROOT/'source/sdd_assets/constitution.md').read_bytes())
        self.assertTrue((ROOT/'source/devstudio_assets/RULES.md').exists())
        self.assertIn('one maintained product',(ROOT/'AGENTS.md').read_text(encoding='utf-8'))


if __name__ == '__main__':
    unittest.main(verbosity=2)
