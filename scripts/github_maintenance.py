"""GitHub administration using existing Git credentials, never printing secrets."""
import base64
import json
import os
import subprocess
import urllib.error
import urllib.request

REPO = 'rasekhisadjad-ctrl/PAA'


def credential_token():
    token = os.environ.get('GH_TOKEN') or os.environ.get('GITHUB_TOKEN')
    if not token:
        env = dict(os.environ,GIT_TERMINAL_PROMPT='0',GCM_INTERACTIVE='never')
        result = subprocess.run(['git','-c','credential.interactive=false','credential','fill'],
                                input='protocol=https\nhost=github.com\n\n',text=True,
                                capture_output=True,env=env)
        values = dict(line.split('=',1) for line in result.stdout.splitlines() if '=' in line)
        token = values.get('password')
        if result.returncode or not token:
            raise ValueError('GitHub authentication is needed in this terminal; do not paste a token into chat')
    return token


def api(method, path, data=None):
    if not path.startswith('/repos/'+REPO+'/') and path != '/repos/'+REPO:
        raise ValueError('GitHub request outside the configured repository')
    token = credential_token()
    request = urllib.request.Request('https://api.github.com'+path,method=method,
        data=json.dumps(data).encode('utf-8') if data is not None else None,
        headers={'Authorization':'Bearer '+token,'Accept':'application/vnd.github+json',
                 'Content-Type':'application/json','X-GitHub-Api-Version':'2022-11-28','User-Agent':'PAA-maintenance'})
    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self,req,fp,code,msg,headers,newurl):
            return None
    try:
        with urllib.request.build_opener(NoRedirect).open(request,timeout=30) as response:
            raw = response.read()
            return json.loads(raw) if raw else {}
    except urllib.error.HTTPError as error:
        raise ValueError('GitHub '+method+' '+path+' returned HTTP '+str(error.code)) from None


def configure_repository(request=api):
    current = request('GET','/repos/'+REPO+'/contents/.github/workflows/sdd-quality.yml?ref=main')
    workflow = base64.b64decode(current['content']).decode('utf-8')
    if '  quality-gate:' not in workflow:
        raise ValueError('Merge the workflow migration first; protecting main now would block the initial migration')
    request('PATCH','/repos/'+REPO,{'allow_auto_merge':False,'delete_branch_on_merge':True})
    policy = {
        'required_status_checks':{'strict':True,'contexts':['Required repository gate']},
        'enforce_admins':True,
        'required_pull_request_reviews':{'required_approving_review_count':0,'require_code_owner_reviews':False},
        'restrictions':None,'allow_force_pushes':False,'allow_deletions':False,
        'required_conversation_resolution':True,
    }
    request('PUT','/repos/'+REPO+'/branches/main/protection',policy)
    return {'protectedBranch':'main','requiredCheck':'Required repository gate','newVersionPublication':'requires full release checks'}
