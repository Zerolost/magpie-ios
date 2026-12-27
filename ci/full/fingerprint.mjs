import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { createHash } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import { createRequire } from 'node:module'
import { resolve } from 'node:path'

const dir = resolve(process.argv[2])
const esbuild = createRequire(dir + '/test.cjs')('esbuild-wasm')
const source = readFileSync('CoreBridge/overlay/mobile_pages_gui.go','utf8')
const runtime = source.split('const mobilePageRuntime = `')[1].split('\n`')[0]
const digests = ['57e9f2dd725494e59f71d28edebbeb43315fbcf10c6283c28979fa4b54b7bdc9','3cfdab44aa5a7939d212d722180bd7b8c5d3e385fd8ec8156bb1f857b3312b61','a2368f3604124bae14dab87279519db175b0c6f794c273da222d3eea580eaf82']
const hash = bytes => createHash('sha256').update(bytes).digest('hex')
for (const [index,v] of [0,7,8].entries()) {
  const archive = `${dir}/${v}.tgz`
  assert.equal(hash(readFileSync(archive)),digests[index])
  const src = execFileSync('tar',['-xzOf',archive,'package/dist/plugin.js'],{encoding:'utf8'})
  const plugin = esbuild.transformSync(src,{format:'cjs',target:'es2020',define:{'import.meta.dir':'"/package/dist"','import.meta.dirname':'"/package/dist"','import.meta.url':'"file:///package/"'}}).code
  const location = new URL('http://127.0.0.1:3535/page/_magpie/service/?lang=zh')
  const trace = []
  let saved, inject
  const window = {setInterval: (...args) => setInterval(...args).unref(),fetch: async (url, init={})=>{
    const path = new URL(url).pathname.split('/service/')[1], method = init.method || 'GET'
    trace.push([method,path,url.search])
    assert.equal(init.credentials,'omit')
    if(inject) {
      const response = await inject(path,method,init)
      if(response) return response
    }
    if (path.startsWith('_gateway/')) {
      const headers = new Headers(init.headers)
      if(method==='GET' && headers.has('content-type')) throw Error('opaque GET preflight HTTP 405')
      if(path.endsWith('/models')) return Response.json({data:[{id:'fixture/text',owned_by:'fixture'}]})
      if(path.endsWith('/quotas')) return Response.json({data:[]})
    }
    if(path==='_data/files') {
      const {operation}=JSON.parse(init.body)
      return Response.json({value:operation==='readdir'?'[]':''})
    }
    if(path==='_reference/cache') {
      if(method==='POST') {saved=Buffer.from(init.body);return new Response(null,{status:204})}
      if(!saved) return new Response('missing',{status:404})
      return new Response(method==='GET'?saved:null,{headers:{'Content-Length':String(saved.length),'X-Magpie-Modified':String(Date.now())}})
    }
    if(path==='_reference/primary/bundle.json') return new Response(readFileSync(dir+'/primary.json'))
    if(path.startsWith('_reference/primary/chunks/')) return new Response(readFileSync(`${dir}/${path.split('.').at(-2)}.zst`))
    throw Error('unexpected outbound request')
  }}
  const document = {createElement:()=>({}),documentElement:{append:el=>assert.fail(el.textContent)}}
  const execute = new Function('window','document','location','options',runtime+'\nconst ready=start(function(module,exports,require){\n'+plugin+'\n});return ready')
  await execute(window,document,location,{reference:true,port:3488})
  const response = await window.fetch('api/bootstrap')
  assert.equal(response.status,200)
  const bootstrap = await response.json()
  assert.equal(bootstrap.gateway.reachable,true,bootstrap.gateway.error)
  assert.equal(bootstrap.models[0]?.id,'fixture/text')
  assert.ok(trace.some(([,path,query])=>path.endsWith('/quotas')&&query==='?kept=1'))
  if (process.argv.includes('--reference')) {
    const download = await window.fetch('api/reload-data',{method:'POST'})
    const info = await download.json()
    assert.equal(download.status,200,info.error)
    assert.ok(saved)
    const end = 4+saved.readUInt32LE()
    const manifest = JSON.parse(saved.subarray(4,end))
    assert.equal(hash(saved.subarray(end)),manifest.files['shared_detector.bin'].sha256)
    assert.equal(info.bank.builtAt,manifest.built_at)
    if(v!==0) assert.equal(info.bank.modelCount,manifest.models.length)
    const detector = manifest.files['shared_detector.bin']
    const parts = detector.parts
    assert.equal(parts.length,2)
    const inspect = async () => {
      const response = await window.fetch('api/bootstrap')
      assert.equal(response.status,200)
      return response.json()
    }
    const reload = async () => {
      const response = await window.fetch('api/reload-data',{method:'POST'})
      return {status:response.status,body:await response.json()}
    }
    const bank = builtAt => ({builtAt,modelCount:manifest.models.length})
    let current = bank(manifest.built_at)
    const cases = ['catalog-503','manifest-502','short-read','zstd-magic','empty-save-500','timeout-mirror','concurrent-refresh']
    const selected = process.argv.find(arg=>arg.startsWith('--case='))?.slice(7)
    if(selected!==undefined) assert.ok(cases.includes(selected),`Unknown case: ${selected}`)
    for(const name of selected?[selected]:cases) {
      const label = `0.2.${v} ${name}`
      const timer = setTimeout(()=>assert.fail(`${label} stalled`),30000)
      const start = trace.length, before = hash(saved)
      const candidate = {...manifest,models:manifest.models.map((model,i)=>i?model:{...model,display_name:`${model.display_name} (${name})`})}
      const concurrent = name==='concurrent-refresh'
      const recovery = name==='timeout-mirror' || concurrent
      const refused = name==='empty-save-500'
      let during, timedRequest
      inject = async (path,method,init) => {
        if(name==='catalog-503' && path.endsWith('/models')) return Response.json({data:[]},{status:503})
        if(path==='_reference/cache' && method==='POST') {
          if(refused) return new Response(null,{status:500})
          if(concurrent) during = await inspect()
        }
        const source = /^_reference\/(primary|mirror)\/(.+)$/.exec(path)
        if(!source) return
        if(source[2]==='bundle.json') return Response.json(candidate,{status:name==='manifest-502'?502:200})
        const part = parts.findIndex(file=>source[2]==='chunks/'+file)
        if(part===-1) throw Error('unexpected reference part')
        if(name==='timeout-mirror' && source[1]==='primary' && part===1) {
          timedRequest = init.signal
          throw new DOMException('Request timed out','TimeoutError')
        }
        const bytes = readFileSync(`${dir}/${part}.zst`)
        if(name==='short-read' && part===1) return new Response(bytes.subarray(0,32))
        if(name==='zstd-magic' && part===0) bytes[0] ^= 1
        return new Response(bytes)
      }
      try {
        const results = name==='catalog-503' ? [] : await Promise.all(Array.from({length:concurrent?2:1},reload))
        const view = await inspect()
        const requests = trace.slice(start)
        const writes = requests.filter(([m,p])=>m==='POST' && p==='_reference/cache').length
        if(recovery) {
          if(concurrent) assert.deepEqual(during.bank,current)
          else {
            assert.ok(timedRequest instanceof AbortSignal)
            assert.ok(requests.some(([,p])=>p==='_reference/mirror/chunks/'+parts[1]))
          }
          assert.equal(writes,1)
          for(const {status,body} of results) {
            assert.equal(status,200,body.error)
            assert.equal(body.error,undefined)
            assert.equal(body.bank.builtAt,candidate.built_at)
          }
          const offset = 4+saved.readUInt32LE()
          assert.deepEqual(JSON.parse(saved.subarray(4,offset)),candidate)
          assert.equal(hash(saved.subarray(offset)),detector.sha256)
          assert.equal(view.bankError,undefined)
          assert.deepEqual(view.bank,bank(candidate.built_at))
          current = view.bank
        } else {
          assert.equal(hash(saved),before)
          assert.deepEqual(view.bank,current)
          assert.equal(writes,refused?1:0)
          if(name==='catalog-503') {
            assert.equal(view.gateway.reachable,false)
            assert.match(view.gateway.error,/HTTP 503/)
            assert.deepEqual(view.models,[])
          } else {
            const [{status,body}] = results
            assert.equal(body.bank.builtAt,current.builtAt)
            assert.match(body.error,refused?/HTTP 500/:/cannot download reference data/)
            assert.equal(status,v===0?200:503)
            assert.equal(view.bankError,body.error)
            if(!refused) {
              const target = name==='manifest-502'?'bundle.json':'chunks/'+parts[Number(name==='short-read')]
              for(const source of ['primary','mirror']) assert.ok(requests.some(([,p])=>p===`_reference/${source}/${target}`))
              if(name==='manifest-502') assert.ok(!requests.some(([,p])=>p.includes('/chunks/')))
            }
          }
        }
        if(name!=='catalog-503') {
          assert.equal(view.gateway.reachable,true)
          assert.equal(view.models[0]?.id,'fixture/text')
        }
        console.log(`PASS ${label}`)
      } catch(error) {
        process.exitCode = 1
        console.error(`FAIL ${label}`,error)
      } finally {
        clearTimeout(timer)
        inject = undefined
      }
    }
  }
  console.log(`0.2.${v}: catalog, query, ${saved?.length||0} snapshot bytes`)
}
