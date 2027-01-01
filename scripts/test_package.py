"""Verify provenance and leakage prevention using a fake test-only executable."""
import hashlib
import json
from pathlib import Path
import tempfile
import unittest
import zipfile
from maintenance import create_package, write_json


class PackageTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.revision = 'a'*40
        for folder in ['source','dist','.artifacts','docs','source/web','data']:
            (self.root/folder).mkdir(parents=True,exist_ok=True)
        (self.root/'source/VERSION').write_text('2.0.54\n',encoding='utf-8')
        for name in ['START_PRODUCT_ANALYSIS_AGENT.cmd','STOP_PRODUCT_ANALYSIS_AGENT.cmd','START_PAA_SILENT.vbs',
                     'ENABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd','DISABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd',
                     'LICENSE','THIRD_PARTY_NOTICES.txt','docs/INSTALLATION_FA.md','docs/SOURCE_ASSET_NOTICE_FA.md','source/web/NotoSans-LICENSE.txt']:
            (self.root/name).write_text('synthetic packaging fixture\n',encoding='utf-8')
        (self.root/'source/web/Vazirmatn.ttf').write_bytes(b'\x00\x01\x00\x00' + b'\x00'*200_000)
        (self.root/'source/web/Vazirmatn-OFL.txt').write_text(
            'SIL OPEN FONT LICENSE Version 1.1\n',encoding='utf-8')
        (self.root/'dist/ProductAnalysisAgent.exe').write_bytes(b'MZ-test-only')
        self.digest = hashlib.sha256(b'MZ-test-only').hexdigest()
        (self.root/'.env').write_text('secret=never-package-this')
        (self.root/'data/paa.db').write_bytes(b'customer data must not be copied')
        (self.root/'WORKBOARD.md').write_text('internal work tracking')
        (self.root/'docs/WORKBOARD_ARCHIVE.md').write_text('internal work archive')
        (self.root/'docs/COLLABORATION_FA.md').write_text('internal collaboration guide')
        (self.root/'AGENTS.md').write_text('internal instructions')
        checks = [{'name':n,'returncode':0} for n in ['sdd','python','toolchain','go','vet','javascript','public-scan']]
        next(x for x in checks if x['name']=='go')['tests'] = {'pass':1,'fail':0,'skip':1}
        write_json(self.root/'.artifacts/checks.json',{'revision':self.revision,'dirty':False,'success':True,'checks':checks})
        write_json(self.root/'dist/build.json',{'revision':self.revision,'dirty':False,'version':'2.0.54','compiler':'go version go1.27.4 windows/amd64','sha256':self.digest,'missingVisualAssets':[]})
        write_json(self.root/'.artifacts/native-smoke.json',{'revision':self.revision,'success':True,'exeSHA256':self.digest})
        write_json(self.root/'.artifacts/public-scan.json',{'revision':self.revision,'dirty':False,'history':True,'success':True})

    def test_only_allowlisted_files_and_verifiable_checksums(self):
        archive = create_package(self.root,self.revision)
        with zipfile.ZipFile(archive) as z:
            self.assertEqual(set(z.namelist()), {
                'ProductAnalysisAgent.exe', 'START_PRODUCT_ANALYSIS_AGENT.cmd',
                'STOP_PRODUCT_ANALYSIS_AGENT.cmd', 'START_PAA_SILENT.vbs',
                'ENABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd', 'DISABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd',
                'LICENSE', 'THIRD_PARTY_NOTICES.txt', 'INSTALLATION_FA.md', 'SOURCE_ASSET_NOTICE_FA.md',
                'NotoSans-LICENSE.txt', 'Vazirmatn-OFL.txt', 'release-manifest.json',
            })
            self.assertNotIn('.env',z.namelist())
            self.assertNotIn('data/paa.db',z.namelist())
            manifest = json.loads(z.read('release-manifest.json'))
            self.assertEqual(manifest['sourceRevision'],self.revision)
            self.assertEqual(manifest['missingVisualAssets'],[])
            self.assertEqual(manifest['bundledVisualAssets'][0]['name'],'Vazirmatn 33.0.3')
            for name,digest in manifest['files'].items():
                self.assertEqual(hashlib.sha256(z.read(name)).hexdigest(),digest)

    def test_changed_binary_and_stale_evidence_block_packaging(self):
        (self.root/'dist/ProductAnalysisAgent.exe').write_bytes(b'changed')
        with self.assertRaises(ValueError):
            create_package(self.root,self.revision)
        (self.root/'dist/ProductAnalysisAgent.exe').write_bytes(b'MZ-test-only')
        write_json(self.root/'.artifacts/native-smoke.json',{'revision':'b'*40,'success':True,'exeSHA256':self.digest})
        with self.assertRaises(ValueError):
            create_package(self.root,self.revision)

    def test_dirty_and_failed_checks_block_packaging(self):
        write_json(self.root/'.artifacts/checks.json',{'revision':self.revision,'dirty':True,'success':True,'checks':[]})
        with self.assertRaises(ValueError):
            create_package(self.root,self.revision)


if __name__ == '__main__':
    unittest.main(verbosity=2)
