async function runJS(source, body) {
  const frame = document.createElement('iframe')
  frame.hidden = true
  document.body.appendChild(frame)
  let timer
  const ops = []
  const host = op => {
    ops.push(op)
    if (op === 'workerArgv') return ''
    if (op === 'processInfo') return JSON.stringify({execPath:'/webkit-test',arch:'arm64'})
    if (op === 'socketAvailable') return false
    throw new Error('NO_GO:'+op)
  }
  try {
    const program = source.replace('__IOS_BUNDLE__',()=>`module.exports.onRequest=async()=>{${body}}`).replace('export async function mobile(', 'async function mobile(')
    if (program.includes('__IOS_BUNDLE__')) throw new Error('Unexpected production source')
    const fn = new frame.contentWindow.Function('mobileIO',`'use strict';\n${program}\nreturn mobile`)(host)
    const deadline = new Promise((_,reject)=>{timer = setTimeout(()=>reject(new Error('Unsettled result')),2500)})
    const result = await Promise.race([fn('onRequest',{}),deadline])
    return {actual:JSON.parse(JSON.stringify(result.body)),ops}
  } catch(error) {
    return {error:String(error),ops}
  } finally {
    clearTimeout(timer)
    frame.remove()
  }
}
const probes = [
  ['arraybuffer-view', `const a = new Uint8Array([3,1,4,1]); const b=Buffer.from(a.buffer,1,2); a[1]=7; b[1]=6; return [b[0],a[2],b.byteLength,b.byteOffset]`, [7,6,2,1]],
  ['typedarray-copy', `const a = new Uint16Array([0x1234,0x1ff]); const b=Buffer.from(a); a[0]=0; return [...b]`, [52,255]],
  ['binary-offset', `const a=Buffer.from([7,8,9]);const b=a.slice(1);b[0]=6;return [a[1],b[1]]`, [6,9]],
  ['hex-prefix', `return [...Buffer.from('11ff-abc','hex')]`, [17,255]],
  ['query-duplicates', `const q=require('node:querystring'); const r=q.parse('a=one+two&a=%2B&b=&error=%E4%BE');return [r.a,r.b,r.error]`, [['one two','+'],'','�']],
  ['events-error-cleanup', `const e=require('node:events');const b=new e.EventEmitter();const p=e.once(b,'data');const err=new Error('fail');b.emit('error',err);try{await p;return 'lost'}catch(f){return [f===err,b.listenerCount('data'),b.listenerCount('error')]}`, [true,0,0]],
  ['events-cancel', `const e=require('node:events');const b=new e.EventEmitter();const c=new AbortController();const p=e.once(b,'done',{signal:c.signal});c.abort();b.emit('done',1);try{await p;return 'ignored'}catch(f){return [f.name,b.listenerCount('done'),b.listenerCount('error')]}`,['AbortError',0,0]],
  ['consumers-cancel-limit', `let reason;const s=new ReadableStream({start(ctrl){ctrl.enqueue(new Uint8Array(2097153))},cancel(r){reason=r}});try {await require('stream/consumers').buffer(s);return 'oversize'} catch(e){return [e.name,reason===e,s.locked]}`,['RangeError',true,false]],
  ['decoder-split', `const D=require('node:string_decoder').StringDecoder;const d=new D('utf8');const b=Buffer.from('🧪');return [d.write(b.slice(0,2)),d.end(b.slice(2))]`,['','🧪']],
  ['posix-relative',`const p=require('node:path/posix');return [p.normalize('../a//b/../c'),p.relative('/a/b','/a/c'),p.basename('/tmp/archive.tar.gz','.gz')]`,['../a/c','../c','archive.tar']],
  ['module-aliases',`const m=require('node:module');return m.builtinModules.every(k=>require(k)===require('node:'+k) && m.isBuiltin(k) && m.isBuiltin('node:'+k))`, true]
]
async function verify() {
  await ready
  if (!window.src) throw new Error('Production source unavailable')
  const results = []
  const checks = await getFile('mobile_module_diff_test.go')
  for (const [name, body, expected] of probes) {
    const result = await runJS(src,body)
    const {actual,error,ops}=result
    const state = ops.length > 3 ? 'host-dependent' : error || JSON.stringify(expected)!==JSON.stringify(actual) ? 'mismatch' : 'ok'
    results.push({name,state,expected,actual,error,otherOps:ops.slice(3)})
  }
  const fixtures = []
  for(const [,name,body] of checks.matchAll(/^\s*"([a-z][a-z0-9-]+)":\s*`([^`]+)`/gm)) {
    if(!body.includes('return {')) continue
    const {actual,error,ops} = await runJS(src,body)
    fixtures.push({name,actual,error,otherOps:ops.slice(3)})
  }
  out.textContent = JSON.stringify({surface:'WebKit only, no Go bridge or Node 22 comparison',length:src.length,results,fixtures},null,2)
  window.webResult = JSON.parse(out.textContent)
  return window.webResult
}
window.checked = verify().catch(e=>{out.textContent=String(e);throw e})
