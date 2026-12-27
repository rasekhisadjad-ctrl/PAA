const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {chromium} = require('playwright');

(async () => {
  const fixture = JSON.parse(fs.readFileSync(process.env.PAA_REPOSITORY_FIXTURE, 'utf8'));
  const out = path.resolve(__dirname, '../.artifacts');
  const browser = await chromium.launch({headless: true});
  const cases = [];
  try {
    for (const locale of ['fa', 'en']) for (const theme of ['neon', 'dotin']) {
      const context = await browser.newContext({viewport: {width: 1440, height: 1000}});
      await context.addInitScript(({locale, theme}) => {
        localStorage.setItem('paa.locale', locale);
        localStorage.setItem('paa.theme', theme);
      }, {locale, theme});
      const page = await context.newPage();
      const errors = [];
      page.on('pageerror', error => errors.push(error.message));
      await page.goto(fixture.url + '/login');
      await page.locator('#authForm').waitFor();
      assert.equal(await page.locator('html').getAttribute('lang'), locale);
      assert.equal(await page.locator('html').getAttribute('dir'), locale === 'fa' ? 'rtl' : 'ltr');
      assert.equal(await page.locator('html').getAttribute('data-theme'), theme);
      assert.equal(await page.locator('#email').evaluate(el => el.validity.valid), false);
      await page.locator('#email').focus();
      await page.keyboard.press('Tab');
      assert.equal(await page.locator('#password').evaluate(el => el === document.activeElement), true);
      const errorDialog = page.locator('#paa-error-dialog');
      await page.locator('#authSubmit').click();
      await errorDialog.waitFor();
      await errorDialog.getByRole('button').click();
      await errorDialog.waitFor({state: 'hidden'});
      await page.locator('#email').fill(fixture.email);
      await page.locator('#password').fill('WrongFixturePass123');
      await page.locator('#authSubmit').click();
      await errorDialog.waitFor();
      await errorDialog.getByRole('button').click();
      await errorDialog.waitFor({state: 'hidden'});
      await page.locator('#password').fill(fixture.password);
      await page.locator('#authSubmit').click();
      await Promise.race([page.locator('#paaRecoveryContinue').waitFor(), page.waitForURL(/\/workspaces$/)]);
      if (await page.locator('#paaRecoveryContinue').isVisible()) await page.locator('#paaRecoveryContinue').click();
      await page.getByRole('button', {name: locale === 'fa' ? 'ورود به فضای شخصی' : 'Open personal workspace', exact: true}).click();
      await page.locator('.app-shell').waitFor();
      assert(await page.locator('.empty').count() > 0, 'dashboard empty state');
      for (const width of [1440, 390]) {
        await page.setViewportSize({width, height: 900});
        await page.screenshot({path: path.join(out, `ui-${locale}-${theme}-${width}.png`)});
        const overflow = await page.evaluate(() => ({width: innerWidth, scroll: document.documentElement.scrollWidth,
          elements: [...document.querySelectorAll('body *')].map(el => ({tag: el.tagName, class: el.className,
            left: el.getBoundingClientRect().left, right: el.getBoundingClientRect().right}))
            .filter(el => el.right > innerWidth + 1 || el.left < -1).slice(0, 12)}));
        assert(overflow.scroll <= width, `horizontal containment ${locale}/${theme}/${width}: ${JSON.stringify(overflow)}`);
      }
      await page.evaluate(() => paaEnterpriseEditor());
      await page.locator('.ent-editor-advanced summary').click();
      assert.equal(await page.locator('#ent-max-tokens').inputValue(), '8500');
      await page.locator('#ent-profile').selectOption('fast');
      assert.equal(await page.locator('#ent-max-tokens').inputValue(), '4096');
      assert.equal(await page.locator('#ent-setting-help').isVisible(), true);
      await page.locator('.ent-info').first().focus();
      await page.keyboard.press('Enter');
      assert.equal(await page.locator('#ent-setting-help').isVisible(), true);
      await page.locator('#ent-setting-help button').click();
      assert.equal(await page.locator('#ent-setting-help').isVisible(), false);
      await page.locator('#ent-profile').selectOption('balanced');
      await page.locator('#ent-temperature').selectOption('0');
      assert.equal(await page.locator('#ent-profile').inputValue(), 'custom');
      if (locale === 'en') assert.match(await page.locator('.ent-editor-advanced').innerText(), /Maximum response per request/);
      for (const width of [1440,390]) {
        await page.setViewportSize({width,height:900});
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'settings fit narrow layout');
        await page.screenshot({path:path.join(out,`enterprise-${locale}-${theme}-${width}.png`)});
      }
      let saveRequest;
      await page.route('**/api/ai/enterprise',async route => {
        saveRequest=route.request().postDataJSON();
        await route.fulfill({status:422,contentType:'application/json',body:JSON.stringify({error:'Fixture connection unavailable'})});
      });
      await page.locator('#ent-token').fill('synthetic-fixture-token');
      await page.locator('#ent-save').click();
      await page.waitForFunction(() => document.getElementById('ent-save')?.disabled === false);
      assert.equal(saveRequest.maxTokens,8500);
      assert.equal(saveRequest.temperature,0);
      assert.equal(saveRequest.profile,'custom');
      assert(await page.locator('#ent-form-status').innerText());
      await page.evaluate(() => closeModal());
      await page.unroute('**/api/ai/enterprise');
      // Create a scoped fixture room through the real route, then use the real
      // room controls. No model invocation is made until explicit consent.
      const id = await page.evaluate(async locale => {
        const room = await post('/meetings', {connectionId:19, model:'meeting', title:'Fixture action review',
          roles:['qa','api'], scope:'team', teamId:10, locale, consent:true});
        go('/meetings?room='+room.id);
        return room.id;
      }, locale);
      await page.locator('.mt-stage').waitFor();
      const openActions=async()=>{
        await page.locator('[data-do=files]').click();
        await page.locator('[data-m=actionList][open]').waitFor();
      };
      const mediaRequests=[];
      page.on('request',req=>{
        if(/\/api\/meetings\/(voice|transcribe)/.test(req.url()))mediaRequests.push(req.url());
      });
      assert.equal(await page.locator('.mt-stage [data-device], .mt-stage video, .mt-stage [data-do=focusSpeaker]').count(),0);
      await page.setViewportSize({width:1440,height:900});
      assert(await page.locator('.mt-thread').evaluate(el=>el.getBoundingClientRect().right<=document.querySelector('.mt-floor').getBoundingClientRect().left));
      await page.setViewportSize({width:locale==='fa'?390:1440,height:900});
      const composer=page.locator('[data-m=input]');
      await composer.fill('Fixture writer input');
      const hostFrame=page.locator('[data-stage-role=host].mt-active .mt-turn-text');
      await hostFrame.filter({hasText:'Fixture writer input'}).waitFor();
      await page.locator('[data-m=who]').selectOption('qa');
      await page.locator('[data-do=ask]').click();
      const writer=page.locator('[data-stage-role=qa].mt-active .mt-turn-text');
      await writer.filter({hasText:'Fixture turn answer.'}).waitFor();
      await page.locator('[data-m=log]').getByText('Fixture writer input',{exact:true}).waitFor();
      await page.locator('[data-m=log]').getByText('Fixture turn answer.',{exact:true}).waitFor();
      assert.equal(await page.locator('.mt-turn-frame:not([hidden])').count(),1);
      assert(parseFloat(await writer.evaluate(el=>getComputedStyle(el).fontSize))>=18);
      await openActions();
      await page.locator('[data-m=taskText]').fill('Fixture action evidence');
      await page.locator('[data-m=taskOwner]').fill('qa');
      await page.locator('[data-do=task]').click();
      const execute=page.locator('[data-do=execute-0]');
      await execute.waitFor();
      let paidRequests=0;
      page.on('request',req=>{
        if(req.method()==='POST'&&req.url().endsWith('/api/meetings/'+id)&&req.postDataJSON()?.action==='execute')paidRequests++;
      });
      page.once('dialog',d=>d.dismiss());
      await execute.click();
      assert.equal(paidRequests,0,'declined review must not request a model');
      page.once('dialog',d=>d.accept());
      await execute.click();
      const draft=page.locator('[data-m=tasks]').getByText('Fixture specialist draft.',{exact:false});
      await draft.waitFor();
      const notice=page.locator('dialog.mt-notice[open]');
      await notice.waitFor();
      await notice.getByRole('button').click();
      assert.equal(paidRequests,1);
      const review=await page.evaluate(id=>get('/meetings/'+id),id);
      assert.equal(review.tasks[0].done,false);
      assert.equal(review.tasks[0].status,'in_progress');
      assert.equal(review.usage.totalTokens,740);
      await page.locator('[data-do=toggle-0]').waitFor();
      page.once('dialog',d=>d.accept('Synthetic completion evidence'));
      await page.locator('[data-do=toggle-0]').click();
      await page.locator('[data-m=tasks]').getByText('Synthetic completion evidence',{exact:true}).waitFor();
      await page.reload();
      await page.locator('.mt-stage').waitFor();
      await openActions();
      await draft.waitFor();
      const completed=await page.evaluate(id=>get('/meetings/'+id),id);
      assert.equal(completed.tasks[0].done,true);
      assert.equal(completed.tasks[0].reviewDraft,'Fixture specialist draft.');
      assert.equal(completed.tasks[0].evidence,'Synthetic completion evidence');
      assert.equal(paidRequests,1,'reload must not repeat review');
      for (const width of [1440,390]) {
        await page.setViewportSize({width,height:900});
        await page.screenshot({path:path.join(out,'meeting-action-'+locale+'-'+theme+'-'+width+'.png')});
        const bounds=await page.evaluate(()=>{
          const measure=el=>({width:el.clientWidth,scroll:el.scrollWidth});
          const doc=document.documentElement,stage=document.querySelector('.mt-stage'),drawer=stage.querySelector('.mt-drawer:not([hidden])');
          return {viewport:innerWidth,document:measure(doc),stage:measure(stage),drawer:drawer?measure(drawer):null,
            overflow:[...stage.querySelectorAll('*')].filter(el=>el.getClientRects().length&&el.clientWidth>0&&el.scrollWidth>el.clientWidth+2)
              .map(el=>[el.tagName,el.className?.baseVal||String(el.className),el.clientWidth,el.scrollWidth]).slice(0,12)};
        });
        assert(bounds.document.scroll<=width+1&&bounds.stage.scroll<=bounds.stage.width+1&&bounds.drawer&&bounds.drawer.scroll<=bounds.drawer.width+1,
          'meeting containment '+locale+'/'+theme+'/'+width+': '+JSON.stringify(bounds));
      }
      page.once('dialog',d=>d.accept());
      await page.locator('[data-do=follow-up]').click();
      await page.waitForURL(url=>url.searchParams.has('room')&&url.searchParams.get('room')!==id);
      await page.locator('.mt-stage').waitFor();
      await openActions();
      await page.locator('[data-m=priorResults] summary').click();
      await page.locator('[data-m=priorResults]').getByText('Synthetic completion evidence',{exact:true}).waitFor();
      assert.equal(mediaRequests.length,0);
      await page.locator('.mt-drawer:not([hidden]) [data-do=dismiss]').click();
      await page.locator('[data-do=exitRoom]').click();
      await page.locator('.logout').waitFor();
      await page.locator('.logout').focus();
      assert.equal(await page.locator('.logout').evaluate(el => el === document.activeElement), true);
      await page.keyboard.press('Enter');
      await page.locator('#authForm').waitFor();
      assert.deepEqual(errors, []);
      cases.push({locale, theme, widths: [1440, 390], keyboard: true, invalidLogin: true, emptyDashboard: true, meetingActionReview: true, completionPersisted: true, writerFrame: true, followUpEvidence: true, noMedia: true});
      await context.close();
    }
    fs.writeFileSync(process.env.PAA_BROWSER_REPORT, JSON.stringify({result: 'PASS', cases,
      scope: 'Current login/workspace/dashboard and meeting action review on real routes and disposable SQLite with loopback model. No live AI/OAuth, physical media or VDI acceptance.'}, null, 2));
  } finally {
    await fetch(fixture.url + '/qa/stop', {method: 'POST'}).catch(() => {});
    await browser.close();
  }
})().catch(error => {console.error(error); process.exitCode = 1;});
