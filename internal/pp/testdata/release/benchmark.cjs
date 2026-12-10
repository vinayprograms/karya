// Fresh process, normal OS page cache. Linux VmHWM is process peak resident memory.
const fs = require('node:fs');
const assert = require('node:assert/strict');
const [, , origin, root, pid] = process.argv;
const now=()=>performance.now();
let cookie;
async function measure(url, options={}) {
  const t=now();
  const response=await fetch(new URL(url, origin), {...options, headers:{...options.headers, ...(cookie?{cookie}: {})}});
  const headers=now()-t;
  cookie=response.headers.get('set-cookie')?.split(';')[0] || cookie;
  const body=await response.text(); assert.equal(response.status,200);
  return {headers, total:now()-t, body};
}
(async()=>{
  const cold=await measure('/'); const project=cold.body.match(/href="(\/projects\/[^"/]+)">Launch</)[1];
  const url=project+'?view=list&window=day&date=2026-02-01';
  const first=await measure(url); const warm=[], ttfb=[];
  for(let i=0;i<20;i++){const r=await measure(url); warm.push(r.total); ttfb.push(r.headers)}
  const z=first.body.match(/href="(\/projects\/[^"/]+\/zettels\/[^"/]+)">/)[1];
  const editor=await measure(z+'/edit');
  const value=k=>editor.body.match(new RegExp(`name="${k}" value="([^"]+)"`))[1];
  const draft='# Preview\n'+'x'.repeat((2<<20)-100);
  const preview=await measure(z+'/preview',{method:'POST',headers:{Origin:origin},body:new URLSearchParams({csrf:value('csrf'),revision:value('revision'),source:draft})});
  const p95=a=>Math.round(a.sort((a,b)=>a-b)[18]);
  console.log(JSON.stringify({zettels:fs.readdirSync(root+'/projects/Launch/notes').length, chooser_ms:Math.round(cold.total), first_page_ms:Math.round(first.total), warm_p95_ms:p95(warm), warm_headers_p95_ms:p95(ttfb), preview_ms:Math.round(preview.total), peak_rss:fs.readFileSync(`/proc/${pid}/status`,'utf8').match(/VmHWM:\s*([^\n]+)/)[1]}));
})().catch(e=>{console.error(e); process.exitCode=1});
