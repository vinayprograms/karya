// Verify native date controls, submission intent and exact Markdown bytes.
const {strict: assert} = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const pw = require('playwright-core');
const [, , origin, root] = process.argv;
const file = path.join(root, 'projects/Launch/notes/20260101000000/README.md');
const original = fs.readFileSync(file, 'utf8');
(async () => {
  const browser = await pw[process.env.ENGINE || 'firefox'].launch({executablePath:process.env.BROWSER_BINARY});
  try {
    for (const javaScriptEnabled of [false, true]) {
      fs.writeFileSync(file, original);
      const ctx = await browser.newContext({javaScriptEnabled});
      const page = await ctx.newPage(); page.setDefaultTimeout(7000);
      await page.goto(origin);
      for (const name of ['Launch', 'Project zettels', 'Launch 0']) await page.getByRole('link',{name,exact:true}).click();
      let expected = original;
      for (const field of ['Scheduled','Deadline']) {
        await page.getByRole('link',{name:'Edit task: Ship',exact:true}).click();
        const group = name => page.getByRole('group',{name,exact:true});
        for (const name of ['Scheduled','Deadline']) for (const endpoint of ['Start','End']) {
          assert.equal(await group(name).getByLabel(endpoint,{exact:true}).getAttribute('type'),'date');
        }
        await group(field).getByRole('checkbox').check();
        const ignored = field === 'Scheduled' ? 'Deadline' : 'Scheduled';
        await group(ignored).getByLabel('Start',{exact:true}).fill('2028-12-31');
        await group(field).getByLabel('Start',{exact:true}).fill(field==='Scheduled'?'2026-03-31':'');
        await group(field).getByLabel('End',{exact:true}).fill(field==='Scheduled'?'2026-04-02':'');
        await page.getByRole('button',{name:'Preview'}).click();
        assert.equal(await group(field).getByRole('checkbox').isChecked(),true);
        assert.equal(await group(ignored).getByRole('checkbox').isChecked(),false);
        assert.equal(fs.readFileSync(file,'utf8'),expected);
        expected = field==='Scheduled'?expected.replace('@s:2026-01-31..2026-02-02','@s:2026-03-31..2026-04-02'):expected.replace(' @d:2026-02-03..2026-02-05','');
        await page.getByRole('button',{name:'Save'}).click();
        assert.equal(fs.readFileSync(file,'utf8'),expected);
      }
      console.log(`${browser.browserType().name()} ${browser.version()} JS=${javaScriptEnabled}: four native date inputs, checked/unchecked preview and independent disk writes passed`);
      await ctx.close();
    }
  } finally { await browser.close(); }
})().catch(e => {console.error(e);process.exitCode=1;});
