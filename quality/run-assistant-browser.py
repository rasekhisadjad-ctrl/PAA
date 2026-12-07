# Linux/WSL QA fixture runner; never used by the Windows application itself.
from pathlib import Path
import os, subprocess, tempfile, time
root=Path(__file__).resolve().parents[1];env=os.environ.copy()
with tempfile.TemporaryDirectory(prefix='paa-browser-') as temporary:
 fixture=Path(temporary)/'fixture.json';env['PAA_BROWSER_FIXTURE']=str(fixture)
 go=env.get('GO_BIN','go')
 with (Path(temporary)/'server.log').open('w') as log:
  process=subprocess.Popen([go,'test','-count=1','-run','^TestAssistantBrowserHTTPFlow$','-v','./...'],cwd=root/'source',env=env,stdout=log,stderr=subprocess.STDOUT)
  try:
   for _ in range(600):
    if fixture.exists():break
    if process.poll() is not None:raise RuntimeError((Path(temporary)/'server.log').read_text())
    time.sleep(.1)
   if not fixture.exists():raise RuntimeError('PAA QA server did not become ready')
   subprocess.run(['node',str(root/'quality/assistant-connection.browser.cjs')],env=env,check=True)
   process.wait(timeout=15)
   if process.returncode:raise RuntimeError((Path(temporary)/'server.log').read_text())
  finally:
   if process.poll() is None:process.terminate()
