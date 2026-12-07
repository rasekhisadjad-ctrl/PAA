"""One-time archive of the exact existing binary, never a build of new source."""
import hashlib
import json
from pathlib import Path
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parents[1]
BASELINE = 'bdeb3c3df591b4c66c50072fe3df5e2aaf6e6a8c'
EXE_SHA256 = '4f05978bc7d031df3eaabad37a9ee48af2aa7f66406ef420d8b54166d71cc5d8'
SUPPORT = ['START_PRODUCT_ANALYSIS_AGENT.cmd','STOP_PRODUCT_ANALYSIS_AGENT.cmd',
           'START_PAA_SILENT.vbs','ENABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd',
           'DISABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd','LICENSE','docs/INSTALLATION_FA.md',
           'docs/SOURCE_ASSET_NOTICE_FA.md','source/web/NotoSans-LICENSE.txt']


def existing_manifest(binary, original, packaging_revision):
    if original.get('version') != '2.0.53' or original.get('exeSHA256') != EXE_SHA256 or hashlib.sha256(binary).hexdigest() != EXE_SHA256:
        raise ValueError('Existing executable does not match the recorded 2.0.53 baseline')
    return {'version':'2.0.53','binarySourceRevision':BASELINE,'packagingRevision':packaging_revision,
            'exeSHA256':EXE_SHA256,'target':'windows/amd64','kind':'existing-binary-repackage',
            'validation':'Archive hashes/provenance checked. No new build, native Windows, live AI/OAuth or VDI acceptance was performed.',
            'dataSchemaChanged':False}


def package():
    if subprocess.check_output(['git','status','--porcelain'],cwd=ROOT):
        raise ValueError('Commit packaging instructions first')
    revision = subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip()
    binary = subprocess.check_output(['git','show',BASELINE+':ProductAnalysisAgent.exe'],cwd=ROOT)
    original = json.loads(subprocess.check_output(['git','show',BASELINE+':RELEASE_MANIFEST_CURRENT.json'],cwd=ROOT))
    manifest = existing_manifest(binary,original,revision)
    payload = {'ProductAnalysisAgent.exe':binary}
    for name in SUPPORT:
        p = ROOT/name
        if p.is_symlink() or not p.resolve().is_relative_to(ROOT.resolve()):
            raise ValueError('Unsafe support file')
        payload[p.name] = p.read_bytes()
    manifest['files'] = {name:hashlib.sha256(data).hexdigest() for name,data in sorted(payload.items())}
    payload['release-manifest.json'] = (json.dumps(manifest,ensure_ascii=False,indent=2)+'\n').encode('utf-8')
    out = ROOT/'dist/existing-2.0.53';out.mkdir(parents=True,exist_ok=True)
    archive = out/'PAA-2.0.53-windows-x64.zip'
    with zipfile.ZipFile(archive,'w',compression=zipfile.ZIP_DEFLATED) as z:
        for name,data in sorted(payload.items()):
            info = zipfile.ZipInfo(name,date_time=(1980,1,1,0,0,0));info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100644 << 16
            z.writestr(info,data)
    (out/'release-manifest.json').write_bytes(payload['release-manifest.json'])
    (out/'SHA256SUMS.txt').write_text(''.join(hashlib.sha256(p.read_bytes()).hexdigest()+'  '+p.name+'\n'
        for p in [archive,out/'release-manifest.json']),encoding='ascii',newline='\n')
    with zipfile.ZipFile(archive) as z:
        if z.testzip() is not None or set(z.namelist()) != set(payload):
            raise ValueError('Archive verification failed')
        for name,digest in manifest['files'].items():
            if hashlib.sha256(z.read(name)).hexdigest() != digest:
                raise ValueError('Archive file hash mismatch')
    print(archive)


if __name__ == '__main__':
    package()
