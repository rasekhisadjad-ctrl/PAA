"""Run current UI against real PAA routes and disposable test-only SQLite."""
from pathlib import Path
import os
import subprocess
import tempfile
import time

root = Path(__file__).resolve().parents[1]
artifacts = root/'.artifacts'
artifacts.mkdir(exist_ok=True)
with tempfile.TemporaryDirectory(prefix='paa-browser-') as temporary:
    fixture = Path(temporary)/'fixture.json'
    env = dict(os.environ,PAA_REPOSITORY_FIXTURE=str(fixture),
               PAA_BROWSER_REPORT=str(artifacts/'browser.json'))
    with (artifacts/'browser-server.log').open('w',encoding='utf-8') as log:
        process = subprocess.Popen(['go','test','-count=1','-run','^TestRepositoryBrowserFixture$','-v','./...'],
                                   cwd=root/'source',env=env,stdout=log,stderr=subprocess.STDOUT)
        try:
            for _ in range(600):
                if fixture.exists():
                    break
                if process.poll() is not None:
                    raise RuntimeError('Browser server failed; inspect .artifacts/browser-server.log')
                time.sleep(.1)
            if not fixture.exists():
                raise RuntimeError('Browser server readiness timed out')
            subprocess.run(['node',str(root/'quality/repository-ui.browser.cjs')],cwd=root,env=env,check=True)
            if process.wait(timeout=15):
                raise RuntimeError('Browser server test failed')
        finally:
            if process.poll() is None:
                process.terminate()
                process.wait(timeout=10)
