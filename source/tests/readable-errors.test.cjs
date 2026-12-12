const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');
const vm = require('node:vm');
const scripts = name => fs.readFileSync('web/'+name, 'utf8');
const raw = 'AI Provider is not usable: Post "https://auth.openai.com/api/accounts/oauth/token": dial tcp 192.0.2.1:443: connectex: actively refused bearer=SECRET_FIXTURE';
function load(english) {
 const ctx = vm.createContext({paaAppearance:{english},arr:value=>Array.isArray(value)?value:[],esc:value=>String(value).replaceAll('<','&lt;')});
 const app = scripts('app.js');
 vm.runInContext(scripts('messages.js')+'\n'+app.slice(app.indexOf('function bidiError'),app.indexOf('const icon='))+app.slice(app.indexOf('function renderAnalysisNotices'),app.indexOf('function paaAIDisplay')),ctx);
 return ctx;
}
test('disk-full failures explain storage and redact paths in both locales', () => {
 for (const english of [false,true]) {
  const ctx=load(english);
  for (const reason of ['There is not enough space on the disk.','The disk is full.','no space left on device']) {
   const raw='Export rendering failed: write C:\\private\\SECRET_FIXTURE.html: '+reason;
   assert.equal(ctx.paaIssueCode(raw),'STORAGE_FULL');
   const info=ctx.paaIssueInfo(raw);
   assert.match(info.title,english?/disk space/i:/فضای دیسک/);
   assert.doesNotMatch(JSON.stringify(info),/SECRET_FIXTURE|C:\\private/);
   if(english)assert.doesNotMatch(JSON.stringify(info),/[\u0600-\u06ff]/);
   assert.equal(ctx.paaIssueInfo('STORAGE_FULL').code,'STORAGE_FULL');
  }
 }
});
test('legacy OAuth refusal is actionable and diagnostic codes remain LTR', () => {
 for (const english of [false,true]) {
  const ctx = load(english);
  const html = ctx.renderAnalysisNotices([raw],true);
  assert.match(html,english?/AI sign-in service could not be reached/:/ارتباط برای تمدید ورود هوش مصنوعی برقرار نشد/);
  assert.match(html, /<p dir="ltr"><code>AI_OAUTH_NETWORK · TCP_CONNECTION_REFUSED/);
  assert.doesNotMatch(html,/192\.0\.2\.1|auth\.openai\.com|SECRET_FIXTURE/);
  if(english)assert.doesNotMatch(html,/[\u0600-\u06ff]/);
 }
});
test('shared API errors preserve known validation and classify safe causes', () => {
 const fa=load(false), en=load(true);
 assert.match(fa.paaResponseMessage({detail:raw},'Fallback',400),/دسترسی شبکه/);
 assert.match(en.paaResponseMessage({detail:'AI_AUTH · HTTP 401',issueCode:'AI_AUTH'},'Fallback',401),/Reconnect in AI settings/);
 assert.match(en.paaResponseMessage(null,'Fallback',401),/Sign in|sign in/i);
 assert.match(fa.paaResponseMessage({detail:'عنوان بیزنس الزامی است'},'Fallback',400),/عنوان بیزنس/);
 assert.equal(en.paaResponseMessage({detail:'<html> error SECRET_FIXTURE',messageKey:'toString'},'Fallback',500),'Fallback');
 assert.equal(fa.paaIssueInfo('AI_OAUTH_TIMEOUT').code,'AI_OAUTH_TIMEOUT');
 assert.equal(en.paaIssueInfo('OUTPUT_GENERATION').title,'The output file could not be generated');
 assert.match(en.paaResponseMessage({messageKey:'source_file_missing',detail:'/secret/path'},'Fallback',404),/^API document not found\.$/);
});
