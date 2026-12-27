import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {createHash} from 'node:crypto'
const source = readFileSync('CoreBridge/overlay/mobile_pages_gui.go','utf8').split('const mobilePageRuntime = `')[1].split('\n`')[0]
const build = new Function('window','location','options',source+'\nreturn load')
let stored
const load = () => build({fetch: async (url,init)=>{
  assert.equal(url.pathname, '/service/_reference/cache')
  if(init.method==='POST') stored = new Uint8Array(init.body)
  return new Response(stored)
}},new URL('https://localhost/service/'),{reference:true,port:3123})
const current = load()
const fs = current('node:fs/promises')
const node = current('fs')
const tmp='/data/reference-refresh-abcdef.bin', final='/data/reference.bin'
const data = Buffer.alloc(140000, 49)
const header = Buffer.from(JSON.stringify({models:['a','b']}))
data.writeUInt32LE(header.length)
header.copy(data,4)
await fs.writeFile(tmp,data)
const handle=await fs.open(tmp,'r')
const length=Buffer.alloc(4)
assert.equal((await handle.read(length)).bytesRead,4)
assert.equal(length.readUInt32LE(),header.length)
const offset=Buffer.alloc(header.length+2)
assert.equal((await handle.read(offset,1,header.length,4)).bytesRead,header.length)
assert.deepEqual(offset.subarray(1,-1),header)
assert.equal((await handle.read(offset,0,1,null)).bytesRead,1)
assert.equal(offset[0],header[0])
assert.equal((await handle.read(offset,0,1,data.length)).bytesRead,0)
await handle.close()
await assert.rejects(handle.read(length),{code:'EBADF'})
await assert.rejects(fs.open(tmp,'w'))
await assert.rejects(fs.open('/data/../tmp','r'))
const hash = createHash('sha256')
let count=0
for await (const chunk of node.createReadStream(tmp,{start:4+header.length})) {hash.update(chunk); count++}
assert.ok(count>1)
assert.equal(hash.digest('hex'),createHash('sha256').update(data.subarray(4+header.length)).digest('hex'))
await fs.rename(tmp,final)
const reopened=load()('node:fs')
const range=[]
for await (const chunk of reopened.createReadStream(final,{start:4,end:3+header.length,highWaterMark:3})) range.push(chunk)
assert.deepEqual(Buffer.concat(range),header)
const disk=await reopened.promises.open(final,'r')
assert.equal((await disk.read(length)).bytesRead,4)
assert.equal(length.readUInt32LE(),header.length)
await disk.close()
console.log('PASS page service file handles, range stream, close, cache reopen')
