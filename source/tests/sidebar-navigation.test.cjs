const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

const app = fs.readFileSync(path.join(__dirname, '../web/app.js'), 'utf8');
const context = vm.createContext({ location: {}, icon: () => '', esc: value => value });
context.paaAppearance = { english: false };
vm.runInContext(fs.readFileSync(path.join(__dirname, '../web/messages.js'), 'utf8'), context);
vm.runInContext(fs.readFileSync(path.join(__dirname, '../web/profile_photo.js'), 'utf8'), context);
const start = app.indexOf('function sidebarDestination(') >= 0 ? app.indexOf('function sidebarDestination(') : app.indexOf('function shell(');
vm.runInContext(app.slice(start, app.indexOf('function logout(')), context);
const routes = [
  ['/', '/'], ['/businesses', '/'], ['/runs', '/'], ['/analysis/71', '/'],
  ['/teams', '/teams'], ['/teams/71', '/teams'], ['/business/71', '/teams'],
  ['/studio', null], ['/studio/settings', null],
  ['/studio/job/dev-1234567890abcdef1234', null],
  ['/swagger-monitor', '/swagger-monitor'], ['/swagger-monitor/71', '/swagger-monitor'],
  ['/swagger-monitor/teams', '/swagger-monitor/teams'],
  ['/database', '/database'], ['/database/backups', '/database/backups'],
  ['/workspaces', '/workspaces'], ['/settings', '/settings'],
  ['/settings/email', null], ['/users', '/users'],
  ['/not-a-route', null], ['/settings-other', null], ['/studio/jobs', null],
];

function render(pathname, role = 'ADMIN') {
  context.location.pathname = pathname;
  context.user = () => ({ role, fullName: 'Fixture' });
  return context.shell('<p>Fixture</p>', 'settings');
}

test('sidebar has exactly the correct current link on every dispatched route', () => {
  for (const [pathname, target] of routes) {
    const html = render(pathname);
    const active = [...html.matchAll(/href="([^"]+)" class="active" aria-current="page"/g)].map(match => match[1]);
    assert.deepEqual(active, target ? [target] : [], pathname);
    const groups = (html.match(/class="nav-studio-group" open/g) || []).length;
    assert.equal(groups, /^\/swagger-monitor(?:\/|$)/.test(target || '') ? 1 : 0, pathname);
  }
});

test('admin destinations are hidden in a regular session', () => {
  const html = render('/settings/email', 'USER');
  assert.doesNotMatch(html, /href="\/settings\/email"|href="\/users"|aria-current="page"/);
});

test('Swagger follows teams and mail setup is absent for admins',()=>{
 const html=render('/teams');
 assert.match(html,/تغییر فضای کاری/);
 assert.doesNotMatch(html,/ارسال ایمیل|href="\/settings\/email"/);
 assert.ok(html.indexOf('مدیریت Swagger')>html.indexOf('تیم‌ها و بیزنس‌ها'));
 assert.ok(html.indexOf('مدیریت Swagger')<html.indexOf('کاوشگر پایگاه داده'));
 assert.doesNotMatch(html,/توسعه هوشمند|href="\/studio/);
});
