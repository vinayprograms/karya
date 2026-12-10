// Run against a disposable pp; save the actual POST attachment, then stop pp.
const pw = require('playwright-core');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {pathToFileURL} = require('node:url');
const [, , origin, root, pid] = process.argv;
(async () => {
 const engines = (process.env.ENGINES || 'chromium').split(',');
 const launch = engine => pw[engine].launch({executablePath:process.env.BROWSER_BINARY});
 const out = path.join(root,'reviewed-export.html');
 const producer = await launch(engines[0]);
 const ctx = await producer.newContext({javaScriptEnabled:false});
 const p = await ctx.newPage();
 await p.goto(origin); await p.getByRole('link',{name:'Launch',exact:true}).click();
 await p.goto(p.url()+'?view=list&scope=all&date=2026-02-01');
 await p.getByRole('link',{name:'Export plan'}).click();
 await p.getByLabel(/All matching pages/).check();
 await p.getByLabel('Scheduled dates',{exact:true}).check();
 await p.getByLabel('Deadlines',{exact:true}).check();
 await p.getByLabel('Group by zettel title').check();
 const download = p.waitForEvent('download');
 await p.getByRole('button',{name:'Download HTML'}).click();
 await (await download).saveAs(out);
 await ctx.close();await producer.close();
 process.kill(Number(pid),'SIGTERM');
 const html = fs.readFileSync(out,'utf8');
 assert.match(html,/Ship/);assert.doesNotMatch(html,/PRIVATE-CANARY|<script\b|<form\b|\/projects\//i);
 for(const engine of engines){
  const browser=await launch(engine);
  try {
   const c=await browser.newContext({offline:true,javaScriptEnabled:false,viewport:{width:320,height:700}});
   const requests=[],errors=[];c.on('request',r=>requests.push(r.url()));
   const page=await c.newPage();page.on('console',m=>{if(m.type()==='error')errors.push(m.text())});
   const url=pathToFileURL(out).href;await page.goto(url);
   assert.deepEqual(requests,[url]);assert.deepEqual(errors,[]);
   assert.equal(await page.locator('h1').innerText(),'Plan snapshot');
   const screenRows=await page.locator('details li').count();assert(screenRows>0);
   const details=page.locator('details').first();await details.locator('summary').click();assert.equal(await details.getAttribute('open'),null);
   await details.locator('summary').focus();await page.keyboard.press('Enter');assert.notEqual(await details.getAttribute('open'),null);
   const fragments=await page.locator('a[href^="#"]').evaluateAll(as=>as.map(a=>a.getAttribute('href').slice(1)));
   for(const id of fragments)assert.equal(await page.locator(`[id="${id}"]`).count(),1);
   await page.getByRole('link',{name:'Return to top'}).click();assert(page.url().endsWith('#top'));
   await page.locator('details').evaluateAll(ds=>ds.forEach(d=>d.removeAttribute('open')));
   await page.emulateMedia({media:'print'});
   assert.equal(await page.locator('.paper li').count(),screenRows);
   for(const node of await page.locator('.paper').all())assert(await node.isVisible());
   for(const node of await page.locator('details').all())assert(!(await node.isVisible()));
   await page.emulateMedia({media:'screen',forcedColors:'active'});
   assert(await page.locator('summary').first().isVisible());
   assert.deepEqual(requests,[url]);await c.close();
   console.log(`${engine} ${browser.version()}: actual POST file after server shutdown; zero subresources; no CSP errors; 320px; keyboard disclosure; fragments; collapsed print rows ${screenRows}; forced colors passed`);
  }finally{await browser.close()}
 }
})().catch(e=>{console.error(e);process.exitCode=1});
