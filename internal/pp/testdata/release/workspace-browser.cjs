// Open only ResponseRecorder output and its local stylesheet. No pp process.
const { chromium } = require('playwright-core');
const assert = require('node:assert/strict');
const { pathToFileURL } = require('node:url');
const { join } = require('node:path');
(async () => {
  const browser = await chromium.launch({executablePath: process.env.BROWSER_BINARY});
  const problems = [];
  try {
    const page = await browser.newPage({javaScriptEnabled:false});
    await page.route(/^https?:/, route => route.abort());
    for (const width of [1280, 320]) {
      await page.setViewportSize({width,height:800});
      for (const view of ['grid','board','timeline','agenda','list']) {
        await page.goto(pathToFileURL(join(process.argv[2],view+'.html')).href);
        try {
          assert.equal(await page.locator('h1').count(),1);
          assert.ok(await page.getByRole('link',{name:new RegExp(`^${view}$`,"i")}).and(page.locator('[aria-current="page"]')).count(), 'missing current view');
          assert.ok(await page.locator('a[href*="/tasks/"][href*="/edit"]').count(),'missing task editor');
          const summary=page.locator('details summary').first();
          if (!await page.locator('details[open]').count()) {await summary.focus(); await page.keyboard.press('Enter');}
          assert.ok(await page.locator('details[open]').count(),'keyboard disclosure');
          assert.ok(await page.evaluate(()=>Array.from(document.styleSheets).some(sheet=>sheet.href?.endsWith('/planner.css'))),'no stylesheet');
          assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'document overflows horizontally');
        } catch(error) {problems.push(`${view} ${width}px: ${error.message}`);}
      }
    }
  } finally {await browser.close();}
  assert.deepEqual(problems,[]);
})().catch(error=>{console.error(error);process.exitCode=1});
