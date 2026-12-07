const fs=require('fs'),assert=require('assert/strict'),path=require('path'),os=require('os');
const {chromium}=require(process.env.PAA_PLAYWRIGHT_MODULE||'playwright');
(async()=>{
const fixture=JSON.parse(fs.readFileSync(process.env.PAA_BROWSER_FIXTURE||path.join(os.tmpdir(),'paa-browser-fixture.json'),'utf8'));
const browser=await chromium.launch({...(process.env.PAA_BROWSER_EXECUTABLE?{executablePath:process.env.PAA_BROWSER_EXECUTABLE}:{}),headless:true,args:['--no-sandbox','--disable-dev-shm-usage']});
const context=await browser.newContext({viewport:{width:1440,height:1000}});
await context.route('https://chatgpt.com/apps/fixture',r=>r.fulfill({contentType:'text/html',body:'<!doctype html><title>Controlled provider fixture</title><p>Authorization fixture</p>'}));
const page=await context.newPage();const errors=[];page.on('pageerror',e=>errors.push(e.message));page.on('response',async response=>{if(response.url().endsWith('/api/assistant/status'))try{console.log('INSTALL STATE',JSON.stringify((await response.json()).install));}catch{}});
const steps=[];const note=s=>{steps.push(s);console.log(s);};
try{
 await page.goto(fixture.url+'/login');await page.locator('#authForm').waitFor();
 assert.equal(await page.getByText('درون‌ریزی اطلاعات نسخه قدیمی (ZIP)',{exact:true}).count(),0);
 await page.locator('#switchMode').click();assert.equal(await page.locator('#firstNameFa').getAttribute('placeholder'),null);assert.equal((await page.locator('#authSub').textContent()).trim(),'');await page.locator('#switchMode').click();note('Login/register cleanup verified in actual browser');
 await page.getByText('رمز عبور را فراموش کرده‌ام',{exact:true}).click();await page.getByText('بازیابی رمز عبور',{exact:true}).waitFor();
 await page.locator('#recoverEmail').fill(fixture.email);await page.locator('#recoverSubmit').click();await page.locator('#recoverConfirm:not(.hidden)').waitFor();
 const delivered=await (await context.request.get(fixture.url+'/qa/state')).json();assert.match(delivered.code,/^[0-9]{6}$/);
 const persian=delivered.code.replace(/\d/g,d=>'۰۱۲۳۴۵۶۷۸۹'[d]);await page.locator('#recoverCode').fill(persian);await page.locator('#recoverPassword').fill('BrowserNewPass123');await page.locator('#recoverSubmit').click();await page.locator('#passwordResetForm').waitFor({state:'detached'});note('Email OTP reset exercised through browser, real PAA HTTP and SMTP sink');
 await page.locator('#email').fill(fixture.email);await page.locator('#password').fill('BrowserNewPass123');await page.locator('#authSubmit').click();await page.getByRole('button',{name:'ورود به فضای شخصی',exact:true}).click();await page.locator('#paa-assistant-launch').waitFor();
 await page.locator('#paa-assistant-launch').click();await page.locator('#paa-assistant [data-action=connect]').click();await page.getByRole('button',{name:'دریافت و راه‌اندازی Codex',exact:true}).click();
 await page.waitForFunction(()=>{const n=document.querySelector('.as-download [role=progressbar]');const v=Number(n?.getAttribute('aria-valuenow'));return v>0&&v<100;},{timeout:20000});
 assert.equal(await page.locator('.as-download svg').count(),1);await page.screenshot({path:path.join(os.tmpdir(),'paa-install-progress.png')});note('Graphical in-panel download progress observed before verified extraction');
 await page.locator('#paa-assistant > header [data-action=close]').click();
 const closedState=await (await context.request.get(fixture.url+'/qa/state')).json();
 await new Promise(resolve=>setTimeout(resolve,1600));
 const idleState=await (await context.request.get(fixture.url+'/qa/state')).json();assert.equal(idleState.statusCalls,closedState.statusCalls);
 await page.locator('#paa-assistant-launch').click();note('Closing panel stopped download polling; reopening resumed existing download');

 await page.getByText('حساب Codex متصل است',{exact:true}).waitFor({timeout:20000});
 let state=await (await context.request.get(fixture.url+'/qa/state')).json();assert.equal(state.installCalls,1);assert(state.connectMethods.every(x=>x==='POST'));note('Install completion proceeded automatically to POST connect');
 await page.locator('.as-sheet > .as-row button').click();await page.locator('#paa-assistant [data-action=connect]').click();await page.getByText('حساب Codex متصل است',{exact:true}).waitFor();state=await (await context.request.get(fixture.url+'/qa/state')).json();assert.equal(state.installCalls,1);await page.locator('.as-sheet > .as-row button').click();note('Reopening connection reused installed runtime without another download');
 await page.locator('#paa-assistant [data-action=connections]').click();await page.locator('.as-plugin-card').waitFor();assert.equal(await page.locator('.as-sheet input[type=password]').count(),0);assert.equal(await page.locator('.as-plugin-logo svg').count(),1);
 await page.locator('.as-plugin-toolbar input').fill('not-in-catalog');await page.getByText('افزونه‌ای برای این فیلتر در فهرست حساب شما موجود نیست.',{exact:true}).waitFor();await page.locator('.as-plugin-toolbar input').fill('Fixture');
 await page.getByRole('button',{name:'افزودن افزونه',exact:true}).click();await page.getByRole('button',{name:'تأیید افزودن و ادامه',exact:true}).click();await page.getByText('منتظر تکمیل ورود',{exact:true}).waitFor();assert.equal(await page.getByText('اتصال برقرار است',{exact:true}).count(),0);
 await context.request.post(fixture.url+'/qa/complete-auth');await page.locator('.as-plugin-state').filter({hasText:'متصل'}).waitFor({timeout:12000});note('Native catalog selection and verified OAuth-state completion, with no inline provider credentials');
 await page.screenshot({path:path.join(os.tmpdir(),'paa-plugin-gallery.png')});await page.getByRole('button',{name:'افزونه‌های من',exact:true}).click();assert.equal(await page.locator('.as-plugin-card').count(),1);
 await page.setViewportSize({width:390,height:844});await page.screenshot({path:path.join(os.tmpdir(),'paa-plugin-mobile.png')});assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),true);note('Installed filter and mobile horizontal containment verified');
 const authFailure=await page.evaluate(async()=>{const sheet=asSheet('Controlled auth failure');let completed=false;asFollowAuthorization(sheet,[],null,async()=>({connected:true,error:'تعویض حساب انجام نشد'}),()=>{completed=true;});await new Promise(resolve=>setTimeout(resolve,40));return {completed,text:sheet.body.textContent};});assert.equal(authFailure.completed,false);assert(authFailure.text.includes('تعویض حساب انجام نشد'));note('Failed account-switch completion cannot be mistaken for an existing connected account');
 assert.deepEqual(errors,[]);note('No browser JavaScript exceptions');
 fs.writeFileSync((process.env.PAA_BROWSER_REPORT||path.join(os.tmpdir(),'paa-browser-flow.json')),JSON.stringify({result:'PASS',steps,scope:'Actual PAA HTTP and SMTP wire sink, controlled Codex protocol subprocess and provider page. Not native Windows or real external OAuth.',browserErrors:errors},null,2));
}catch(error){console.log('VISIBLE SHEET',await page.locator('.as-sheet').innerText().catch(()=>''));console.log('SERVER STATE',await (await context.request.get(fixture.url+'/qa/state')).json());await page.screenshot({path:path.join(os.tmpdir(),'paa-browser-failure.png')});throw error;}finally{await context.request.post(fixture.url+'/qa/stop').catch(()=>{});await browser.close();}
})().catch(e=>{console.error(e);process.exit(1)});
