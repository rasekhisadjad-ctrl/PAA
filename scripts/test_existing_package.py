import unittest
from package_existing import existing_manifest


class ExistingTests(unittest.TestCase):
    def test_changed_binary_and_wrong_version_are_rejected(self):
        for manifest in [{'version':'2.0.54'}, {'version':'2.0.53','exeSHA256':'0'*64}]:
            with self.assertRaises(ValueError):
                existing_manifest(b'not the recorded executable',manifest,'a'*40)

    def test_download_and_guarded_port_recovery_are_first(self):
        from pathlib import Path
        root = Path(__file__).resolve().parents[1]
        intro = (root/'README.md').read_text(encoding='utf-8').split('## درباره')[0]
        for text in ['releases/latest','ProductAnalysisAgent.exe','STOP_PRODUCT_ANALYSIS_AGENT.cmd']:
            self.assertIn(text,intro)
        stop = (root/'STOP_PRODUCT_ANALYSIS_AGENT.cmd').read_text(encoding='utf-8')
        self.assertIn('IMAGENAME eq ProductAnalysisAgent.exe',stop)
        self.assertIn('8765',stop)
