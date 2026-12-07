"""Verify portable skill snapshots and shared, credential-free editor setup."""
import hashlib
import json
from pathlib import Path
import subprocess
import unittest

ROOT = Path(__file__).resolve().parents[1]


class SkillTests(unittest.TestCase):
    def test_complete_portable_skill_inventory(self):
        data = json.loads((ROOT/'.agents/skills-inventory.json').read_text(encoding='utf-8'))
        self.assertEqual(len(data['skills']),46)
        actual = {p.parent.name for p in (ROOT/'.agents/skills').glob('*/SKILL.md')}
        self.assertEqual(actual,{s['name'] for s in data['skills']})
        for skill in data['skills']:
            for name, digest in skill['files'].items():
                p = ROOT/'.agents/skills'/skill['name']/name
                self.assertFalse(p.is_symlink())
                self.assertEqual(hashlib.sha256(p.read_bytes()).hexdigest(),digest,str(p))

    def test_shared_tasks_not_ignored(self):
        p = ROOT/'.vscode/tasks.json'
        data = json.loads(p.read_text(encoding='utf-8'))
        self.assertGreaterEqual(len(data['tasks']),3)
        for name in ['.vscode/tasks.json','.agents/skills/ponytail/SKILL.md']:
            out = subprocess.run(['git','check-ignore','--no-index',name],cwd=ROOT,capture_output=True)
            self.assertNotEqual(out.returncode,0,name)

    def test_owner_preferences_are_portable(self):
        s = (ROOT/'AGENTS.md').read_text(encoding='utf-8')
        self.assertIn('time estimate',s)
        self.assertIn('سجاد',s)
        self.assertIn('اگه میخوای شمرده و ساده بهت توضیح بدم ماجرا رو',s)


if __name__ == '__main__':
    unittest.main(verbosity=2)
