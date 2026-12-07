"""Exercise maintenance behavior with isolated files, not a customer's data."""
import json
from pathlib import Path
import tempfile
import unittest
from maintenance import read_version, go_test_counts, require_checks, public_findings


class MaintenanceTests(unittest.TestCase):
    def test_single_version_rejects_invalid_values(self):
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            (root/'source').mkdir()
            p = root/'source/VERSION'
            p.write_text('2.0.54\n',encoding='utf-8')
            self.assertEqual(read_version(root),'2.0.54')
            p.write_text('2.0.54; run something',encoding='utf-8')
            with self.assertRaises(ValueError):
                read_version(root)

    def test_counts_only_real_go_test_events(self):
        events = [{'Action':'pass','Package':'p'},{'Action':'pass','Test':'TestA'},
                  {'Action':'skip','Test':'TestOptional'},{'Action':'fail','Test':'TestB'}]
        self.assertEqual(go_test_counts('\n'.join(json.dumps(x) for x in events)),
                         {'pass':1,'fail':1,'skip':1})

    def test_failed_or_stale_checks_cannot_authorize_package(self):
        good = {'revision':'a'*40,'dirty':False,'success':True,'checks':[{'name':'go','returncode':0}]}
        require_checks(good,'a'*40)
        for change in [{'revision':'b'*40},{'dirty':True},{'success':False},
                       {'checks':[{'name':'go','returncode':1}]}]:
            with self.assertRaises(ValueError):
                require_checks(dict(good,**change),'a'*40)

    def test_scanner_reports_locations_without_secret_values(self):
        secret = 'ghp_' + 'A'*36
        findings = public_findings('config.txt',('token='+secret).encode())
        self.assertTrue(findings)
        self.assertNotIn(secret,json.dumps(findings))
        self.assertEqual(public_findings('readme.txt',b'No real token here.'),[])


if __name__ == '__main__':
    unittest.main(verbosity=2)
