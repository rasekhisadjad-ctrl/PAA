import unittest
from package_existing import SUPPORT, existing_manifest


class ExistingTests(unittest.TestCase):
    def test_existing_package_has_only_product_support_files(self):
        self.assertEqual(set(SUPPORT), {
            'START_PRODUCT_ANALYSIS_AGENT.cmd', 'STOP_PRODUCT_ANALYSIS_AGENT.cmd',
            'START_PAA_SILENT.vbs', 'ENABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd',
            'DISABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd', 'LICENSE',
            'docs/INSTALLATION_FA.md', 'docs/SOURCE_ASSET_NOTICE_FA.md',
            'source/web/NotoSans-LICENSE.txt',
        })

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
