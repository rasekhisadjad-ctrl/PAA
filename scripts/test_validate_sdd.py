"""Executable negative tests for the release gate, using isolated repository copies."""
from pathlib import Path
import json,shutil,subprocess,tempfile,unittest
ROOT=Path(__file__).resolve().parents[1]
class GateTests(unittest.TestCase):
 @classmethod
 def setUpClass(cls):
  cls.temp=tempfile.TemporaryDirectory();cls.root=Path(cls.temp.name)/'paa'
  shutil.copytree(ROOT,cls.root,ignore=shutil.ignore_patterns('*.exe','*.log','__pycache__','rollback','evidence'))
 @classmethod
 def tearDownClass(cls):cls.temp.cleanup()
 def check_mutation(self,name,mutate):
  p=self.root/name;before=p.read_bytes()
  try:
   mutate(p)
   out=subprocess.run(['python3',str(self.root/'scripts/validate_sdd.py')],capture_output=True,text=True)
   self.assertNotEqual(out.returncode,0,'Gate missed '+name)
  finally:p.write_bytes(before)
 def test_unmapped_requirement(self):
  self.check_mutation('specs/012-sdd-revision-integrity/spec.md',lambda p:p.write_text(p.read_text()+'\n- **FR-999**: This unmapped requirement must fail.\n'))
 def test_missing_test(self):
  self.check_mutation('specs/012-sdd-revision-integrity/traceability.json',lambda p:p.write_text(p.read_text().replace('TestSDDChatPublishesMatchingRevision','TestDoesNotExist')))
 def test_route_contract_drift(self):
  def mutate(p):
   d=json.loads(p.read_text());d['paths'].pop('/api/assistant/providers');p.write_text(json.dumps(d))
  self.check_mutation('specs/023-tour-and-private-item-actions/contracts/openapi.json',mutate)
 def test_constitution_drift(self):
  self.check_mutation('source/sdd_assets/constitution.md',lambda p:p.write_text(p.read_text()+'\nDrift\n'))
 def test_wrong_active_feature(self):
  self.check_mutation('.specify/feature.json',lambda p:p.write_text('{"feature_dir":"specs/001-analysis-agent-sdd"}'))
 def test_code_drift_requires_review(self):
  self.check_mutation('source/sdd_revision_v110.go',lambda p:p.write_text(p.read_text()+'\n// unreviewed code drift\n'))
if __name__=='__main__':unittest.main(verbosity=2)
