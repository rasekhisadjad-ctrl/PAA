"""One-time trusted-main delivery of the recorded existing 2.0.53 executable."""
import hashlib
import json
import os
from pathlib import Path
import subprocess
from github_maintenance import api, REPO
from draft_release import upload_assets, publish_completed_release
from package_existing import BASELINE

ROOT = Path(__file__).resolve().parents[1]


def main():
    if os.environ.get('GITHUB_ACTIONS') != 'true' or os.environ.get('GITHUB_REF') != 'refs/heads/main':
        raise ValueError('Run the existing-binary delivery workflow on trusted main')
    revision = subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip()
    if api('GET','/repos/'+REPO+'/branches/main')['commit']['sha'] != revision:
        raise ValueError('Main advanced; retry delivery at the new revision')
    out = ROOT/'dist/existing-2.0.53'
    manifest = json.loads((out/'release-manifest.json').read_text(encoding='utf-8'))
    scan = json.loads((ROOT/'.artifacts/public-scan.json').read_text(encoding='utf-8'))
    if (manifest['version']!='2.0.53' or manifest['binarySourceRevision']!=BASELINE
            or manifest['packagingRevision']!=revision or scan.get('revision')!=revision
            or scan.get('dirty') is not False or scan.get('history') is not True or scan.get('success') is not True):
        raise ValueError('Existing archive and clean history scan must match this revision')
    for tag in api('GET','/repos/'+REPO+'/tags?per_page=100'):
        if tag['name']=='v2.0.53' and tag['commit']['sha']!=BASELINE:
            raise ValueError('Existing tag has different provenance')
    releases = api('GET','/repos/'+REPO+'/releases?per_page=100')
    existing = next((r for r in releases if r['tag_name']=='v2.0.53'),None)
    if existing and (not existing['draft'] or existing['target_commitish']!=BASELINE):
        raise ValueError('Refuse to replace an existing release')
    payload = {'tag_name':'v2.0.53','target_commitish':BASELINE,'name':'PAA 2.0.53 - Windows x64',
               'draft':True,'prerelease':False,'body':(ROOT/'docs/RELEASE_2.0.53_FA.md').read_text(encoding='utf-8')}
    release = (api('PATCH','/repos/'+REPO+'/releases/'+str(existing['id']),payload) if existing
               else api('POST','/repos/'+REPO+'/releases',payload))
    files = [out/n for n in ['PAA-2.0.53-windows-x64.zip','release-manifest.json','SHA256SUMS.txt']]
    upload_assets(release,files,os.environ.get('GITHUB_TOKEN'))
    uploaded = api('GET','/repos/'+REPO+'/releases/'+str(release['id']))
    for file in files:
        asset = next(a for a in uploaded['assets'] if a['name']==file.name)
        if asset.get('digest')!='sha256:'+hashlib.sha256(file.read_bytes()).hexdigest():
            raise ValueError('Server asset digest mismatch: '+file.name)
    release = publish_completed_release(release['id'],[f.name for f in files])
    print('Published existing-binary release: '+release['html_url'])


if __name__ == '__main__':
    main()
