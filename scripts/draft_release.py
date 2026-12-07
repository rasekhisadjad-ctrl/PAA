"""Upload a complete draft; publish only authorized, fully checked versions."""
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
                   'Visual asset limitations: '+json.dumps(manifest.get('missingVisualAssets',[]))+'.'}


def upload_assets(release, files, token):
    if not release.get('draft'):
        raise ValueError('Assets may only be uploaded to a draft')
    base = release['upload_url'].split('{',1)[0]
    parsed = urllib.parse.urlparse(base)
    if parsed.scheme != 'https' or parsed.netloc != 'uploads.github.com' or parsed.path != '/repos/'+REPO+'/releases/'+str(release['id'])+'/assets':
        raise ValueError('Unexpected release asset upload destination')
    if not token:
        raise ValueError('Authenticated release upload is required')
    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self,req,fp,code,msg,headers,newurl):
            return None
    opener = urllib.request.build_opener(NoRedirect)
    for file in files:
        name = file.name
        old = next((a for a in release.get('assets',[]) if a['name']==name),None)
        if old:
            api('DELETE','/repos/'+REPO+'/releases/assets/'+str(old['id']))
        request = urllib.request.Request(base+'?'+urllib.parse.urlencode({'name':name}),method='POST',
            data=file.read_bytes(),headers={'Authorization':'Bearer '+token,'Content-Type':'application/octet-stream','User-Agent':'PAA-maintenance'})
        with opener.open(request,timeout=120) as response:
            json.load(response)


def publish_completed_release(release_id, names, request=api):
    path = '/repos/'+REPO+'/releases/'+str(release_id)
    release = request('GET',path)
    uploaded = {a['name'] for a in release.get('assets',[]) if a.get('size',0)>0}
    if not release.get('draft') or not set(names).issubset(uploaded):
        raise ValueError('All release assets must exist in the draft before publication')
    return request('PATCH',path,{'draft':False,'make_latest':'true'})


def main():
    if os.environ.get('GITHUB_REF') != 'refs/heads/main' or os.environ.get('GITHUB_ACTIONS') != 'true':
        raise ValueError('Run the approved release workflow on trusted main')
    revision = subprocess.check_output(['git','rev-parse','HEAD'],cwd=ROOT,text=True).strip()
    if api('GET','/repos/'+REPO+'/branches/main')['commit']['sha'] != revision:
        raise ValueError('Main advanced while validating; run the workflow for the new revision')
    manifest = json.loads((ROOT/'dist/release-manifest.json').read_text(encoding='utf-8'))
    releases = api('GET','/repos/'+REPO+'/releases?per_page=100')
    existing = next((r for r in releases if r['tag_name']=='v'+manifest['version']),None)
    payload = draft_payload(manifest,revision,existing)
    release = (api('PATCH','/repos/'+REPO+'/releases/'+str(existing['id']),payload) if existing
               else api('POST','/repos/'+REPO+'/releases',payload))
    files = [ROOT/'dist'/n for n in ['PAA-'+manifest['version']+'-windows-x64.zip','release-manifest.json','SHA256SUMS.txt']]
    upload_assets(release,files,os.environ.get('GITHUB_TOKEN'))
    if os.environ.get('PAA_PUBLISH_RELEASE') == 'true':
        release = publish_completed_release(release['id'],[f.name for f in files])
    (ROOT/'.artifacts/release-draft.json').write_text(json.dumps({'draft':release['draft'],'url':release['html_url'],'revision':revision},indent=2)+'\n',encoding='utf-8')
    print(('Draft ready: ' if release['draft'] else 'Release published: ')+release['html_url'])


if __name__ == '__main__':
    main()
