import unittest
from draft_release import draft_payload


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


if __name__ == '__main__':
    unittest.main(verbosity=2)
