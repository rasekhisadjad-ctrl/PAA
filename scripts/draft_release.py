"""Trusted-main draft preparation only. Never publishes a release."""
import json
import os
from pathlib import Path
import re
import subprocess
import urllib.parse
import urllib.request
from github_maintenance import api, REPO

ROOT = Path(__file__).resolve().parents[1]


def draft_payload(manifest, revision, existing=None):
    version = manifest['version']
    if not re.fullmatch(r'\d+\.\d+\.\d+',version) or manifest['sourceRevision'] != revision:
        raise ValueError('Release manifest must match the validated source revision')
    if existing is not None and (not existing.get('draft') or existing.get('target_commitish') not in (None,revision)):
        raise ValueError('An existing published release or different draft revision cannot be overwritten')
    return {'tag_name':'v'+version,'target_commitish':revision,'name':'PAA '+version,
            'draft':True,'prerelease':False,
            'body':'Draft prepared from '+revision+'. See the package manifest and SHA256SUMS. '
                   'Native startup/SQLite health were checked; live AI/OAuth, target monorepo and Windows VDI acceptance remain separate. '
                   'Visual asset limitations: '+json.dumps(manifest.get('missingVisualAssets',[]))+'. Final publication requires the owner decision.'}


def main():
    if os.environ.get('GITHUB_REF') != 'refs/heads/main' or os.environ.get('GITHUB_ACTIONS') != 'true':
        raise ValueError('Run the approved draft workflow on trusted main')
    revision = subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip()
    if api('GET','/repos/'+REPO+'/branches/main')['commit']['sha'] != revision:
        raise ValueError('Main advanced while validating; run the workflow for the new revision')
    manifest = json.loads((ROOT/'dist/release-manifest.json').read_text(encoding='utf-8'))
    releases = api('GET','/repos/'+REPO+'/releases?per_page=100')
    existing = next((r for r in releases if r['tag_name']=='v'+manifest['version']),None)
    payload = draft_payload(manifest,revision,existing)
    release = (api('PATCH','/repos/'+REPO+'/releases/'+str(existing['id']),payload) if existing
               else api('POST','/repos/'+REPO+'/releases',payload))
    base = release['upload_url'].split('{',1)[0]
    parsed = urllib.parse.urlparse(base)
    if parsed.scheme != 'https' or parsed.netloc != 'uploads.github.com' or parsed.path != '/repos/'+REPO+'/releases/'+str(release['id'])+'/assets':
        raise ValueError('Unexpected release asset upload destination')
    token = os.environ.get('GITHUB_TOKEN')
    if not token:
        raise ValueError('The trusted release job token is required')
    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self,req,fp,code,msg,headers,newurl):
            return None
    opener = urllib.request.build_opener(NoRedirect)
    for name in ['PAA-'+manifest['version']+'-windows-x64.zip','release-manifest.json','SHA256SUMS.txt']:
        old = next((a for a in release.get('assets',[]) if a['name']==name),None)
        if old:
            api('DELETE','/repos/'+REPO+'/releases/assets/'+str(old['id']))
        request = urllib.request.Request(base+'?'+urllib.parse.urlencode({'name':name}),method='POST',
            data=(ROOT/'dist'/name).read_bytes(),headers={'Authorization':'Bearer '+token,'Content-Type':'application/octet-stream','User-Agent':'PAA-maintenance'})
        with opener.open(request,timeout=120) as response:
            json.load(response)
    (ROOT/'.artifacts/release-draft.json').write_text(json.dumps({'draft':True,'url':release['html_url'],'revision':revision},indent=2)+'\n',encoding='utf-8')
    print('Draft ready: '+release['html_url'])


if __name__ == '__main__':
    main()
