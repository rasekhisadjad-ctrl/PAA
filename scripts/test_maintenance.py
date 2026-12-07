"""Exercise maintenance behavior with isolated files, not a customer's data."""
import json
from pathlib import Path
import tempfile
import unittest
from maintenance import read_version, go_test_counts, node_test_counts, require_checks, public_findings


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
        checks = [{'name':n,'returncode':0} for n in ['sdd','python','toolchain','go','vet','javascript','public-scan']]
        next(c for c in checks if c['name']=='go')['tests'] = {'pass':1}
        good = {'revision':'a'*40,'dirty':False,'success':True,'checks':checks}
        require_checks(good,'a'*40)
        for change in [{'revision':'b'*40},{'dirty':True},{'success':False},
                       {'checks':[{'name':'go','returncode':1}]}]:
            with self.assertRaises(ValueError):
                require_checks(dict(good,**change),'a'*40)

    def test_node_counts_use_tap_summary_not_nested_results(self):
        output = '    # pass 2\n    # fail 0\n# pass 19\n# fail 1\n# skipped 3\n'
        self.assertEqual(node_test_counts(output),{'pass':19,'fail':1,'skip':3})

    def test_scanner_reports_locations_without_secret_values(self):
        secret = 'ghp_' + 'A'*36
        findings = public_findings('config.txt',('token='+secret).encode())
        self.assertTrue(findings)
        self.assertNotIn(secret,json.dumps(findings))
        self.assertEqual(public_findings('readme.txt',b'No real token here.'),[])

    def test_github_setup_refuses_to_lock_out_initial_migration(self):
        import base64
        from github_maintenance import configure_repository
        calls = []
        def fake_api(method,path,data=None):
            calls.append(method)
            return {'content':base64.b64encode(b'old workflow without aggregate').decode()}
        with self.assertRaises(ValueError):
            configure_repository(fake_api)
        self.assertEqual(calls,['GET'])

    def test_github_policy_allows_solo_review_without_force_push(self):
        import base64
        from github_maintenance import configure_repository
        writes = []
        def fake_api(method,path,data=None):
            if method == 'GET':
                return {'content':base64.b64encode(b'  quality-gate:\n').decode()}
            writes.append((method,path,data))
            return {}
        configure_repository(fake_api)
        policy = next(data for method,path,data in writes if method == 'PUT')
        self.assertEqual(policy['required_pull_request_reviews']['required_approving_review_count'],0)
        self.assertFalse(policy['allow_force_pushes'])
        self.assertFalse(policy['allow_deletions'])
        self.assertTrue(policy['enforce_admins'])
        self.assertEqual(policy['required_status_checks']['contexts'],['Required repository gate'])


if __name__ == '__main__':
    unittest.main(verbosity=2)
