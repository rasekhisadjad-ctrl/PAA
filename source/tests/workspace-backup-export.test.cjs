const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');

(async () => {
  let password = 'short';
  let downloads = 0;
  let waiting = 0;
  const calls = [];
  const notifications = [];
  const context = vm.createContext({
    document: {
      documentElement: { dataset: { theme: 'neon' } },
      getElementById: id => id === 'paaScopeExportPassword' ? { value: password } : null,
      createElement: () => ({ click() { downloads++; } }),
      addEventListener() {},
    },
    location: { origin: 'http://127.0.0.1:8765' },
    URL,
    token: () => 'demo-session',
    paaBeginWait() { waiting++; return () => waiting--; },
    fetch: async (url, options) => {
      calls.push({ url, options });
      return new Response('backup fixture');
    },
    setTimeout(callback) { callback(); },
    toast(...notification) { notifications.push(notification); },
    paaChooseExportStyle() { assert.fail('backup must never ask for a report style'); },
  });
  context.paaAppearance = { english: false };
  vm.runInContext(fs.readFileSync('web/messages.js','utf8'),context);
  vm.runInContext(fs.readFileSync('web/export_identity.js', 'utf8'), context);
  vm.runInContext(fs.readFileSync('web/database_ui_v180.js', 'utf8'), context);
  await context.paaScopedExport();
  assert.equal(calls.length, 0);
  assert.equal(notifications[0][1], 'error');
  password = '🔑'.repeat(9);
  await context.paaScopedExport();
  assert.equal(calls.length, 0);
  password = 'fixture-password';
  await context.paaScopedExport();
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url.pathname, '/api/database/workspace-export');
  assert.equal(calls[0].url.searchParams.get('exportStyle'), 'system');
  assert.equal(calls[0].options.method, 'POST');
  assert.equal(calls[0].options.headers.Authorization, 'Bearer demo-session');
  assert.deepEqual(JSON.parse(calls[0].options.body), { password });
  assert.equal(downloads, 1);
  assert.equal(waiting, 0);

  for (const [theme, choice] of [['neon','system'], ['dotin','dotin']]) {
    let exportedURL;
    context.document.documentElement.dataset.theme = theme;
    context.paaSaveResponse = async url => { exportedURL = url; };
    await context.paaFileDownload('/api/analysis/40/export/html');
    assert.equal(exportedURL.searchParams.get('exportStyle'), choice);
  }
})().catch(error => { console.error(error); process.exitCode = 1; });
