"""Deterministic local/CI checks and Windows builds. No application startup."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import socket
import tempfile
import time
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parents[1]
GO_VERSION = '1.27.4'
SECRET_PATTERNS = {
    'private-key': rb'-----BEGIN (?:RSA |EC |OPENSSH )?PRIVATE KEY-----',
    'github-token': rb'(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{40,})',
    'openai-token': rb'sk-proj-[A-Za-z0-9_-]{30,}',
}


def read_version(root=ROOT):
    value = (root/'source/VERSION').read_text(encoding='utf-8').strip()
    if not re.fullmatch(r'\d+\.\d+\.\d+',value):
        raise ValueError('source/VERSION must contain a numeric semantic version')
    return value


def git(*args, root=ROOT):
    return subprocess.check_output(['git',*args],cwd=root).decode('utf-8').strip()


def write_json(path, value):
    path.parent.mkdir(parents=True,exist_ok=True)
    path.write_text(json.dumps(value,ensure_ascii=False,indent=2)+'\n',encoding='utf-8',newline='\n')


def validate_vazirmatn_asset(root=ROOT):
    font = root/'source/web/Vazirmatn.ttf'
    license_file = root/'source/web/Vazirmatn-OFL.txt'
    data = font.read_bytes()
    license_text = license_file.read_text(encoding='utf-8')
    if len(data) < 200_000 or data[:4] != b'\x00\x01\x00\x00':
        raise ValueError('Embedded Vazirmatn asset is missing or invalid')
    if 'SIL OPEN FONT LICENSE Version 1.1' not in license_text:
        raise ValueError('Vazirmatn OFL 1.1 license text is missing')
    return {
        'name': 'Vazirmatn 33.0.3',
        'sourceRevision': '6e553e33489a8f9dfaccc76860a2e3f3c1e66de7',
        'sha256': hashlib.sha256(data).hexdigest(),
        'licenseSHA256': hashlib.sha256(license_file.read_bytes()).hexdigest(),
    }


def go_test_counts(output):
    counts = dict.fromkeys(('pass','fail','skip'),0)
    for line in output.splitlines():
        try:
            event = json.loads(line)
        except ValueError:
            continue
        if event.get('Test') and event.get('Action') in counts:
            counts[event['Action']] += 1
    return counts


def node_test_counts(output):
    return {key:int((re.search(r'^# '+label+r' (\d+)$',output,re.MULTILINE) or [None,0])[1])
            for key,label in [('pass','pass'),('fail','fail'),('skip','skipped')]}


def require_checks(report, revision):
    required = {'sdd','python','toolchain','go','vet','javascript','public-scan'}
    if (report.get('revision') != revision or report.get('dirty') is not False
            or report.get('success') is not True or not report.get('checks')
            or any(c.get('returncode') != 0 for c in report['checks'])
            or not required.issubset({c['name'] for c in report['checks']})
            or not any(c['name']=='go' and c.get('tests',{}).get('pass',0)>0 for c in report['checks'])):
        raise ValueError('Successful checks for this exact clean revision are required')


def public_findings(name, content):
    findings = []
    for kind, pattern in SECRET_PATTERNS.items():
        for match in re.finditer(pattern,content):
            findings.append({'path':name,'kind':kind,'line':content[:match.start()].count(b'\n')+1})
    # This is deliberately a pattern scan, not a guarantee of absence of secrets.
    return findings


def scan(root=ROOT, history=False):
    findings, gaps = [], []
    paths = set(git('ls-files',root=root).splitlines())
    paths.update(git('ls-files','--others','--exclude-standard',root=root).splitlines())
    for name in sorted(paths):
        p = root/name
        if not p.is_file():
            continue
        if p.is_symlink() or not p.resolve().is_relative_to(root.resolve()):
            gaps.append({'path':name,'reason':'unsafe path'});continue
        if p.stat().st_size > 30*1024*1024:
            gaps.append({'path':name,'reason':'above pattern-scan limit'});continue
        if p.name.startswith('.env') and p.name != '.env.example' or p.name in ('paa.db','state.json','secrets.key'):
            findings.append({'path':name,'kind':'possible-installation-data'})
        findings.extend(public_findings(name,p.read_bytes()))
    archive_count = 0
    if history:
        # Inspect actual historical ZIP blob contents, without extracting paths.
        for row in git('rev-list','--objects','--all',root=root).splitlines():
            if ' ' not in row:
                continue
            sha, name = row.split(' ',1)
            if not name.lower().endswith('.zip'):
                continue
            try:
                size = int(git('cat-file','-s',sha,root=root))
                if size > 30*1024*1024:
                    raise ValueError('compressed archive above 30 MiB limit')
                data = subprocess.check_output(['git','cat-file','blob',sha],cwd=root)
                with zipfile.ZipFile(io.BytesIO(data)) as archive:
                    if len(archive.infolist()) > 10000 or sum(f.file_size for f in archive.infolist()) > 100*1024*1024:
                        raise ValueError('expanded archive scan limit exceeded')
                    for member in archive.infolist():
                        if member.is_dir():
                            continue
                        path = member.filename.replace('\\','/')
                        location = name+'@'+sha[:12]+'!'+path
                        if path.lower().endswith(('.zip','.7z','.rar')):
                            gaps.append({'path':location,'reason':'nested archive requires review'})
                        if Path(path).name in ('.env','paa.db','secrets.key') or '/data/' in '/'+path:
                            findings.append({'path':location,'kind':'possible-installation-data'})
                        findings.extend(public_findings(location,archive.read(member)))
                archive_count += 1
            except (OSError,ValueError,zipfile.BadZipFile,RuntimeError,subprocess.CalledProcessError) as error:
                gaps.append({'path':name+'@'+sha[:12],'reason':type(error).__name__})
    report = {'revision':git('rev-parse','HEAD',root=root),'dirty':bool(git('status','--porcelain',root=root)),
              'history':history,'scope':'current tracked/unignored files and historical ZIPs' if history else 'current tracked/unignored files',
              'scannedFiles':len(paths),'historicalArchives':archive_count,'findings':findings,'coverageGaps':gaps,
              'manualReview':'Ownership, organizational material and licenses require owner review; pattern scanning cannot determine these rights.',
              'success':not findings and not gaps}
    write_json(root/'.artifacts/public-scan.json',report)
    return report


def run_logged(name, command, report, cwd=ROOT, env=None):
    started = time.monotonic()
    try:
        result = subprocess.run(command,cwd=cwd,env=env,capture_output=True,text=True,encoding='utf-8',errors='replace')
        output, code = result.stdout+result.stderr, result.returncode
    except OSError as error:
        output, code = str(error), 127
    logfile = ROOT/'.artifacts'/ (name+'.log')
    logfile.parent.mkdir(exist_ok=True)
    logfile.write_text(output,encoding='utf-8')
    entry = {'name':name,'returncode':code,'seconds':round(time.monotonic()-started,2),
             'log':logfile.relative_to(ROOT).as_posix()}
    if name in ('go','race'):
        entry['tests'] = go_test_counts(output)
    elif name == 'python':
        match = re.search(r'Ran (\d+) tests?',output)
        skipped = re.search(r'skipped=(\d+)',output)
        total, skips = int(match[1]) if match else 0, int(skipped[1]) if skipped else 0
        errors = sum(int(m[1]) for m in re.finditer(r'(?:failures|errors)=(\d+)',output))
        entry['tests'] = {'pass':max(0,total-skips-errors),'fail':errors,'skip':skips}
    elif name == 'javascript':
        entry['tests'] = node_test_counts(output)
    report['checks'].append(entry)
    print(name+': '+('PASS' if code == 0 else 'FAIL')+' ('+entry['log']+')',flush=True)
    return code


def check(browser=False, race=False):
    report = {'revision':git('rev-parse','HEAD'),'dirty':bool(git('status','--porcelain')),
              'platform':sys.platform,'checks':[],'success':False}
    try:
        run_logged('sdd',[sys.executable,'-X','utf8','scripts/validate_sdd.py'],report)
        run_logged('python',[sys.executable,'-X','utf8','-m','unittest','discover','-s','scripts','-p','test_*.py','-v'],report)
        code = run_logged('toolchain',['go','version'],report)
        if code == 0 and not re.search(r'\bgo'+re.escape(GO_VERSION)+r'\b',(ROOT/'.artifacts/toolchain.log').read_text(encoding='utf-8')):
            report['checks'][-1]['returncode'] = 1
            print('Required compiler: go'+GO_VERSION,flush=True)
        run_logged('go',['go','test','-json','-count=1','./...'],report,cwd=ROOT/'source')
        run_logged('vet',['go','vet','./...'],report,cwd=ROOT/'source')
        tests = sorted(str(p.relative_to(ROOT/'source')) for p in (ROOT/'source/tests').glob('*.test.cjs'))
        run_logged('javascript',['node','--test','--test-reporter=tap',*tests],report,cwd=ROOT/'source')
        for p in sorted((ROOT/'quality').glob('*.test.cjs')):
            run_logged('quality-'+p.stem,['node',str(p)],report,cwd=ROOT/'source')
        public = scan(history=False)
        report['checks'].append({'name':'public-scan','returncode':0 if public['success'] else 1,'log':'.artifacts/public-scan.json'})
        if race:
            run_logged('race',['go','test','-race','-json','-count=1','-run','TestSDD|TestAssistantEdit|TestAssistantPersisted|TestMeeting|TestStudio','./...'],report,cwd=ROOT/'source')
        if browser:
            run_logged('browser',[sys.executable,'-X','utf8','quality/run-repository-browser.py'],report)
        report['success'] = all(c['returncode'] == 0 for c in report['checks'])
    finally:
        write_json(ROOT/'.artifacts/checks.json',report)
    return report['success']


def build():
    font_info = validate_vazirmatn_asset()
    compiler = subprocess.check_output(['go','version'],text=True).strip()
    if not re.search(r'\bgo'+re.escape(GO_VERSION)+r'\b',compiler):
        raise ValueError('Install the pinned Go '+GO_VERSION+' compiler before building')
    out = ROOT/'dist';out.mkdir(exist_ok=True)
    binary = out/'ProductAnalysisAgent.exe'
    env = dict(os.environ,GOOS='windows',GOARCH='amd64',CGO_ENABLED='0')
    subprocess.run(['go','build','-buildvcs=false','-trimpath','-ldflags=-H=windowsgui','-o',str(binary),'.'],cwd=ROOT/'source',env=env,check=True)
    metadata = {'version':read_version(),'revision':git('rev-parse','HEAD'),
                'dirty':bool(git('status','--porcelain')),'compiler':compiler,
                'sha256':hashlib.sha256(binary.read_bytes()).hexdigest(),
                'bundledVisualAssets':[font_info],
                'missingVisualAssets':[],
                'nativeAcceptance':'not implied by compilation'}
    write_json(out/'build.json',metadata)
    print('Built '+str(binary),flush=True)


def smoke():
    if os.name != 'nt':
        raise ValueError('Native smoke requires Windows; cross-compilation is not native execution')
    with socket.socket() as existing:
        if existing.connect_ex(('127.0.0.1',8765)) == 0:
            raise ValueError('Close the running PAA instance before the isolated native smoke test')
    revision = git('rev-parse','HEAD')
    binary = ROOT/'dist/ProductAnalysisAgent.exe'
    report = {'revision':revision,'version':read_version(),'success':False,
              'scope':'Windows background and foreground EXE, SQLite restart, health and HTML; excludes visible browser, VDI and live AI'}
    with tempfile.TemporaryDirectory(prefix='paa-native-') as temporary:
        root = Path(temporary)
        shutil.copyfile(binary,root/binary.name)
        with socket.socket() as sock:
            sock.bind(('127.0.0.1',0));port = sock.getsockname()[1]
        env = dict(os.environ,PAA_DATA_HOME=str(root/'disposable-data'),
                   PAA_BIND='127.0.0.1:'+str(port),PAA_SWAGGER_AUTO='0')
        base = 'http://127.0.0.1:'+str(port)
        try:
            for args in (['--background'], []):
                mode = 'background' if args else 'direct'
                process = subprocess.Popen([str(root/binary.name), *args],env=env,cwd=root)
                try:
                    deadline = time.monotonic() + 30
                    while time.monotonic() < deadline:
                        if process.poll() is not None:
                            raise ValueError(mode+' application exited before health was ready')
                        try:
                            with urllib.request.urlopen(base+'/api/health',timeout=.5) as response:
                                health = json.load(response)
                            break
                        except OSError:
                            time.sleep(.15)
                    else:
                        raise ValueError(mode+' health readiness timed out')
                    if health.get('version') != read_version() or health.get('status') != 'ok' or not (root/'disposable-data/paa.db').is_file():
                        raise ValueError(mode+' health/version/SQLite check failed')
                    with urllib.request.urlopen(base+'/',timeout=5) as page:
                        if b'<html' not in page.read().lower():
                            raise ValueError(mode+' HTML unavailable')
                    print(mode+' Windows EXE: health, SQLite and HTML passed',flush=True)
                finally:
                    if process.poll() is None:
                        process.terminate();process.wait(timeout=10)
            report['success'] = True
            report['exeSHA256'] = hashlib.sha256(binary.read_bytes()).hexdigest()
        finally:
            write_json(ROOT/'.artifacts/native-smoke.json',report)


def create_package(root, revision):
    def load(name):
        return json.loads((root/name).read_text(encoding='utf-8'))
    require_checks(load('.artifacts/checks.json'),revision)
    font_info = validate_vazirmatn_asset(root)
    build_info = load('dist/build.json')
    binary = root/'dist/ProductAnalysisAgent.exe'
    digest = hashlib.sha256(binary.read_bytes()).hexdigest()
    if (build_info.get('revision') != revision or build_info.get('dirty') is not False
            or build_info.get('version') != read_version(root) or build_info.get('sha256') != digest
            or not re.search(r'\bgo'+re.escape(GO_VERSION)+r'\b',build_info.get('compiler',''))):
        raise ValueError('Build metadata/binary does not match this clean revision and pinned compiler')
    native = load('.artifacts/native-smoke.json')
    if native.get('revision') != revision or native.get('success') is not True or native.get('exeSHA256') != digest:
        raise ValueError('Successful native startup evidence for this exact executable is required')
    public = load('.artifacts/public-scan.json')
    if public.get('revision') != revision or public.get('dirty') is not False or public.get('history') is not True or public.get('success') is not True:
        raise ValueError('Successful current/history scan for this clean revision is required')
    files = {'ProductAnalysisAgent.exe':binary}
    for name in ['START_PRODUCT_ANALYSIS_AGENT.cmd','STOP_PRODUCT_ANALYSIS_AGENT.cmd','START_PAA_SILENT.vbs',
                 'ENABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd','DISABLE_BACKGROUND_MONITOR_ON_LOGIN.cmd','LICENSE','THIRD_PARTY_NOTICES.txt',
                 'docs/INSTALLATION_FA.md','docs/SOURCE_ASSET_NOTICE_FA.md','source/web/NotoSans-LICENSE.txt','source/web/Vazirmatn-OFL.txt']:
        files[Path(name).name] = root/name
    payload = {}
    for name,file in files.items():
        if file.is_symlink() or not file.resolve().is_relative_to(root.resolve()) or not file.is_file():
            raise ValueError('Missing or unsafe package input: '+name)
        payload[name] = file.read_bytes()
    manifest = {'version':read_version(root),'sourceRevision':revision,'target':'windows/amd64',
                'compiler':build_info['compiler'],'status':'release candidate; publication requires successful full release workflow',
                'files':{name:hashlib.sha256(data).hexdigest() for name,data in sorted(payload.items())},
                'bundledVisualAssets':build_info.get('bundledVisualAssets',[font_info]),
                'missingVisualAssets':build_info.get('missingVisualAssets',[]),
                'acceptanceLimit':'Native startup is not Windows VDI, live AI/OAuth or target monorepo acceptance.'}
    payload['release-manifest.json'] = (json.dumps(manifest,ensure_ascii=False,indent=2)+'\n').encode('utf-8')
    archive = root/'dist'/('PAA-'+read_version(root)+'-windows-x64.zip')
    with zipfile.ZipFile(archive,'w',compression=zipfile.ZIP_DEFLATED) as output:
        for name,data in sorted(payload.items()):
            info = zipfile.ZipInfo(name,date_time=(1980,1,1,0,0,0))
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = 0o100644 << 16
            output.writestr(info,data)
    write_json(root/'dist/release-manifest.json',manifest)
    sums = ''.join(hashlib.sha256(p.read_bytes()).hexdigest()+'  '+p.name+'\n'
                   for p in [archive,root/'dist/release-manifest.json'])
    (root/'dist/SHA256SUMS.txt').write_text(sums,encoding='ascii',newline='\n')
    return archive


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('command',choices=['check','build','scan','smoke','github-setup','package'])
    parser.add_argument('--browser',action='store_true')
    parser.add_argument('--race',action='store_true')
    parser.add_argument('--history',action='store_true')
    args = parser.parse_args()
    if args.command == 'check':
        return 0 if check(args.browser,args.race) else 1
    if args.command == 'build':
        build();return 0
    if args.command == 'smoke':
        smoke();return 0
    if args.command == 'package':
        if git('status','--porcelain'):
            raise ValueError('Commit source changes before packaging; installation data is not a source input')
        print(create_package(ROOT,git('rev-parse','HEAD')));return 0
    if args.command == 'github-setup':
        from github_maintenance import configure_repository
        write_json(ROOT/'.artifacts/github-settings.json',configure_repository());return 0
    report = scan(history=args.history)
    print(json.dumps({k:report[k] for k in ('scannedFiles','historicalArchives','findings','coverageGaps')},ensure_ascii=False))
    return 0 if report['success'] else 1


if __name__ == '__main__':
    try:
        sys.exit(main())
    except (OSError,ValueError,subprocess.CalledProcessError) as error:
        print('PAA maintenance failed: '+str(error),file=sys.stderr)
        sys.exit(1)
