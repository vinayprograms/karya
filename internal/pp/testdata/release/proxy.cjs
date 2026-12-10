// Browser companion to TestDedicatedPlannerProxy. The browser-only resolver
// maps the test hostname to loopback and rejects other nonlocal DNS names.
const {chromium} = require('playwright-core');
const assert = require('node:assert/strict');
(async () => {
  const origin = process.argv[2];
  const browser = await chromium.launch({executablePath:process.env.BROWSER_BINARY,args:['--no-proxy-server',`--host-resolver-rules=MAP ${new URL(origin).hostname} 127.0.0.1,MAP * ~NOTFOUND,EXCLUDE 127.0.0.1`]});
  try {
    const ctx = await browser.newContext({ignoreHTTPSErrors:true, javaScriptEnabled:false});
    const page = await ctx.newPage();
    const form = origin + '/?q=PRIVATE-QUERY-TEST';
    await page.goto(form);
    const posting = page.waitForRequest(r => r.method() === 'POST');
    await page.getByRole('button', {name:'Save'}).click();
    const headers = await (await posting).allHeaders();
    assert.equal(headers.origin, origin);
    assert.equal(await page.locator('body').innerText(), 'submitted');
    await page.goto(form);
    await page.getByRole('link', {name:'External'}).click();
    assert.equal(await page.locator('body').innerText(), 'external-ok');
    console.log(`Chromium ${browser.version()}: native HTTPS POST and cross-origin no-referrer navigation passed`);
  } finally { await browser.close(); }
})().catch(e => {console.error(e);process.exitCode=1;});
