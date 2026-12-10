// Optional release tooling, not a browser build dependency.
const pw = require('playwright-core');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {execFileSync} = require('node:child_process');
const {pathToFileURL} = require('node:url');
const [, , origin, root] = process.argv;
const engine = process.env.ENGINE || 'chromium';
const file = path.join(root, 'projects/Launch/notes/20260101000000/README.md');
const original = fs.readFileSync(file);

(async () => {
  const browser = await pw[engine].launch({executablePath: process.env.BROWSER_BINARY});
  try {
    for (const javaScriptEnabled of [false, true]) {
      fs.writeFileSync(file, original);
      const ctx = await browser.newContext({javaScriptEnabled, viewport: {width:320,height:700}});
      const external = [];
      ctx.on('request', r => { if (new URL(r.url()).origin !== origin) external.push(r.url()); });
      const p = await ctx.newPage(); p.setDefaultTimeout(7000);
      await p.goto(origin); await p.getByRole('link', {name:'Launch', exact:true}).click();
      const project = p.url();
      await p.getByRole('link', {name:'Project zettels'}).click();
      await p.getByRole('link', {name:'Launch 0',exact:true}).click();
      await p.getByRole('link', {name:'Edit source'}).click();
      const area = p.getByLabel('Markdown source');
      const text = await area.inputValue();
      const edited = original.toString().replace('Owner-only prose.', 'Browser edit.');
      await area.fill(text.replace('Owner-only prose.', 'Browser edit.'));
      await p.getByRole('button',{name:'Preview'}).click();
      assert.deepEqual(fs.readFileSync(file), original);
      await p.getByRole('button',{name:'Save'}).click();
      assert.deepEqual(fs.readFileSync(file), Buffer.from(edited));
      await p.getByRole('link',{name:'Edit source'}).click();
      const env = {...process.env, HOME:path.join(root,'home'), PROJECTS:path.join(root,'projects')};
      const cli = (...args) => execFileSync('bin/todo', args, {env, encoding:'utf8'});
      assert.match(cli('ls','Launch'), /Ship/);
      cli('transition','Launch','TODO','Follow up 0','DOING');
      const disk = fs.readFileSync(file); assert.notDeepEqual(disk, Buffer.from(edited));
      await area.fill('Stale draft to recover');
      const stale = p.waitForResponse(r=>r.request().method()==='POST');
      await p.getByRole('button',{name:'Save'}).click(); assert.equal((await stale).status(),409);
      assert.match(await p.locator('main').innerText(), /Stale draft to recover/);
      assert.deepEqual(fs.readFileSync(file),disk);
      await p.goto(project+'?view=list&date=2026-02-01&window=day');
      await p.getByRole('link',{name:'Export plan'}).click();
      await p.getByLabel(/All matching pages/).check();
      const attachment = p.waitForEvent('download');
      await p.getByRole('button',{name:'Download HTML'}).click();
      const out = path.join(root,'snapshot.html'); await (await attachment).saveAs(out);
      const html = fs.readFileSync(out,'utf8'); assert.match(html,/Ship/);
      assert.doesNotMatch(html,/PRIVATE-CANARY|Browser edit\.|<script\b|<form\b|\/projects\//i);
      await ctx.close(); assert.deepEqual(external,[]);
      const offline = await browser.newContext({offline:true,javaScriptEnabled:false});
      const requests=[]; offline.on('request',r=>requests.push(r.url()));
      const snapshot=await offline.newPage(); const url=pathToFileURL(out).href;
      await snapshot.goto(url); assert.match(await snapshot.locator('body').innerText(), /Ship/);
      assert.deepEqual(requests,[url]); await offline.close();
      console.log(`${engine} ${browser.version()} javascript=${javaScriptEnabled}: source bytes, stale CLI edit and offline snapshot passed`);
    }
  } finally { await browser.close(); }
})().catch(e=>{console.error(e); process.exitCode=1});
