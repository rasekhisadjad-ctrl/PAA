"""Executable negative tests for the release gate, using isolated repository copies."""
from pathlib import Path
import json,shutil,subprocess,sys,tempfile,unittest
ROOT=Path(__file__).resolve().parents[1]
class GateTests(unittest.TestCase):
 @classmethod
 def setUpClass(cls):
  cls.temp=tempfile.TemporaryDirectory();cls.root=Path(cls.temp.name)/'paa'
  shutil.copytree(ROOT,cls.root,ignore=shutil.ignore_patterns('.git','node_modules','dist','.artifacts','*.exe','*.log','__pycache__','rollback','evidence'))
  cls.baseline=cls.run_gate()
  if cls.baseline.returncode != 0:
   cls.temp.cleanup()
   raise AssertionError('Unmodified gate must pass before mutation tests:\n'+cls.baseline.stdout+cls.baseline.stderr)
 @classmethod
 def run_gate(cls):
  return subprocess.run([sys.executable,'-X','utf8',str(cls.root/'scripts/validate_sdd.py')],capture_output=True,text=True,encoding='utf-8')
 @classmethod
 def tearDownClass(cls):cls.temp.cleanup()
 def check_mutation(self,name,mutate):
  p=self.root/name;before=p.read_bytes()
  try:
   mutate(p)
   out=self.run_gate()
   self.assertNotEqual(out.returncode,0,'Gate missed '+name)
  finally:p.write_bytes(before)
 def test_baseline(self):
  self.assertEqual(self.baseline.returncode,0)
 def test_cmd_checkout_newlines(self):
  p=self.root/'RESET_LOCAL_DATA.cmd';before=p.read_bytes()
  try:
   for newline in (b'\n',b'\r\n'):
    p.write_bytes(before.replace(b'\r\n',b'\n').replace(b'\n',newline))
    result=self.run_gate();self.assertEqual(result.returncode,0,result.stderr)
  finally:p.write_bytes(before)
 def test_unknown_hash_policy(self):
  def mutate(p):
   d=json.loads(p.read_text(encoding='utf-8'));d['hashPolicy']='invalid';p.write_text(json.dumps(d),encoding='utf-8')
  self.check_mutation('specs/sdd-audit.json',mutate)
 def test_missing_python_test(self):
  self.check_mutation('specs/059-github-maintenance/traceability.json',lambda p:p.write_text(p.read_text(encoding='utf-8').replace('HashTests.test_cmd_lf_crlf_equivalent','HashTests.test_missing'),encoding='utf-8'))
 def test_unmapped_requirement(self):
  self.check_mutation('specs/012-sdd-revision-integrity/spec.md',lambda p:p.write_text(p.read_text(encoding='utf-8')+'\n- **FR-999**: This unmapped requirement must fail.\n'))
 def test_missing_test(self):
  self.check_mutation('specs/012-sdd-revision-integrity/traceability.json',lambda p:p.write_text(p.read_text(encoding='utf-8').replace('TestSDDChatPublishesMatchingRevision','TestDoesNotExist')))
 def test_route_contract_drift(self):
  def mutate(p):
   d=json.loads(p.read_text(encoding='utf-8'));d['paths'].pop('/api/assistant/providers');p.write_text(json.dumps(d))
  self.check_mutation('specs/023-tour-and-private-item-actions/contracts/openapi.json',mutate)
 def test_constitution_drift(self):
  self.check_mutation('source/sdd_assets/constitution.md',lambda p:p.write_text(p.read_text(encoding='utf-8')+'\nDrift\n'))
 def test_wrong_active_feature(self):
  self.check_mutation('.specify/feature.json',lambda p:p.write_text('{"feature_dir":"specs/001-analysis-agent-sdd"}'))
 def test_code_drift_requires_review(self):
  self.check_mutation('source/sdd_revision_v110.go',lambda p:p.write_text(p.read_text(encoding='utf-8')+'\n// unreviewed code drift\n'))
if __name__=='__main__':unittest.main(verbosity=2)
