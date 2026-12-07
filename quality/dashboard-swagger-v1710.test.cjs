const fs=require('node:fs');const assert=require('node:assert/strict');
const root=__dirname+'/../source/';
const app=fs.readFileSync(root+'web/app.js','utf8');
const css=fs.readFileSync(root+'web/styles.css','utf8');
const monitor=fs.readFileSync(root+'web/swagger_monitor.js','utf8');
assert.match(app,/paa-dashboard-stats/);
assert.match(app,/paa-dashboard-recent/);
assert.ok(!/\['بیزنس‌ها',d\.businessCount,'folder','\/businesses'\]/.test(app));
assert.ok(!app.includes('وضعیت تیم‌ها، بیزنس‌ها و تحلیل‌های اخیر در یک نگاه.'));
assert.ok(!app.includes('آخرین اجراهای ثبت‌شده.'));
assert.match(css,/\.paa-dashboard-recent \.table-wrap thead th \{text-align:center!important/);
for(const rule of ['.sidebar nav > a:hover','.sidebar nav .nav-studio-parent:hover','.sidebar nav .nav-studio-children a:hover','.tree-row:hover'])assert.ok(css.includes(rule),rule);
// v1.7.11 intentionally removed the unnecessary HTTP confirmation checkbox.
assert.ok(!monitor.includes('acknowledgePlainHTTP'));
assert.ok(monitor.includes('HTTP / HTTPS'));
assert.ok(monitor.includes('کشف گروه‌ها'));
console.log('PASS: 13 dashboard, menu and OZONE form assertions');
