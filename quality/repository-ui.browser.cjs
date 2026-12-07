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
      await page.locator('.logout').focus();
      assert.equal(await page.locator('.logout').evaluate(el => el === document.activeElement), true);
      await page.keyboard.press('Enter');
      await page.locator('#authForm').waitFor();
      assert.deepEqual(errors, []);
      cases.push({locale, theme, widths: [1440, 390], keyboard: true, invalidLogin: true, emptyDashboard: true});
      await context.close();
    }
    fs.writeFileSync(process.env.PAA_BROWSER_REPORT, JSON.stringify({result: 'PASS', cases,
      scope: 'Current login/workspace/dashboard shell on real routes and disposable SQLite. No live AI/OAuth or target monorepo acceptance.'}, null, 2));
  } finally {
    await fetch(fixture.url + '/qa/stop', {method: 'POST'}).catch(() => {});
    await browser.close();
  }
})().catch(error => {console.error(error); process.exitCode = 1;});
