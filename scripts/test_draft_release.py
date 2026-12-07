import unittest
from draft_release import draft_payload, publish_completed_release


class DraftTests(unittest.TestCase):
    def test_release_is_always_a_draft_from_the_built_revision(self):
        value = draft_payload({'version':'2.0.54','sourceRevision':'a'*40},'a'*40)
        self.assertIs(value['draft'],True)
        self.assertEqual(value['target_commitish'],'a'*40)
        self.assertEqual(value['tag_name'],'v2.0.54')

    def test_stale_manifest_and_published_release_are_rejected(self):
        manifest = {'version':'2.0.54','sourceRevision':'a'*40}
        with self.assertRaises(ValueError):
            draft_payload(manifest,'b'*40)
        with self.assertRaises(ValueError):
            draft_payload(manifest,'a'*40,{'draft':False})

    def test_incomplete_upload_cannot_be_published(self):
        def fake(method,path,data=None):
            self.assertEqual(method,'GET')
            return {'draft':True,'assets':[]}
        with self.assertRaises(ValueError):
            publish_completed_release(1,['package.zip'],fake)

    def test_complete_draft_is_published_only_after_asset_check(self):
        calls = []
        def fake(method,path,data=None):
            calls.append(method)
            if method == 'GET':return {'draft':True,'assets':[{'name':'package.zip','size':1}]}
            self.assertFalse(data['draft'])
            return {'draft':False}
        publish_completed_release(1,['package.zip'],fake)
        self.assertEqual(calls,['GET','PATCH'])


if __name__ == '__main__':
    unittest.main(verbosity=2)
