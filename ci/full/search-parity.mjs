import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'
const source = readFileSync('CoreBridge/overlay/bun_compat.js','utf8')
const B = Function(source.slice(source.indexOf('const mobileBufferLimit ='),source.indexOf('const Buffer = MobileBuffer'))+'\nreturn MobileBuffer')()
let seed = 18391
function random(n) {
  seed = (Math.imul(seed,1664525)+1013904223) >>> 0
  return seed % n
}
for (let run = 0; run < 4096; run++) {
  const n = random(512), m = random(100), fill = random(256)
  const input = Buffer.alloc(n,fill), target = Buffer.alloc(m,fill)
  for (let j = 0; j < run % 17; j++) input[random(n)] = random(256)
  if (m) target[random(m)] = random(256)
  if (run % 3 === 0 && n >= m) target.copy(input,random(n - m + 1))
  const hay = B.from(input), needle = B.from(target)
  for (const start of [0, -n, n, random(n + 3), -random(n + 2)]) {
    assert.equal(hay.indexOf(needle, start),input.indexOf(target, start),String(run))
  }
}
console.log('PASS 20480 byte-search comparisons')
