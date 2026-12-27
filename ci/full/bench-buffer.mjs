import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {execFileSync} from 'node:child_process'
import {performance} from 'node:perf_hooks'
const path = 'CoreBridge/overlay/bun_compat.js'
const source = process.argv[2] ? execFileSync('git',['show',`${process.argv[2]}:${path}`],{encoding:'utf8'}) : readFileSync(path,'utf8')
const B = Function(source.slice(source.indexOf('const mobileBufferLimit ='),source.indexOf('const Buffer = MobileBuffer'))+'\nreturn MobileBuffer')()
const n=4096, m=96
for(const name of ['repeated-prefix','binary']) {
  const hay = B.alloc(n,97), needle = B.alloc(m,97)
  needle[m-2] = 98
  if(name==='binary') for(let i=0;i<n;i++) hay[i]=(i*17)&255
  hay.set(needle,n-m)
  const expected=Buffer.from(hay).indexOf(needle)
  const sample=()=>{const start=performance.now();assert.equal(hay.indexOf(needle),expected);return performance.now()-start}
  for(let i=0;i<3;i++) sample()
  const raw=Array.from({length:21},sample), times=raw.slice().sort((a,b)=>a-b)
  console.log(JSON.stringify({name,n,m,expected,p50_ms:times[10],p95_ms:times[19],ops_s:21000/raw.reduce((a,b)=>a+b),maxRSSKiB:process.resourceUsage().maxRSS,raw}))
}
