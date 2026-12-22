package gui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
)

func mobilePageInstalled(dir string) bool {
	rel, err := filepath.Rel(filepath.Join(settings.Dir(), "ios-plugins"), dir)
	return err == nil && filepath.IsLocal(rel) && strings.HasPrefix(rel, "bundle-")
}

func mobilePageService(w http.ResponseWriter, r *http.Request, p *pluginPage, rel string) bool {
	if !mobilePageInstalled(p.dir) || !strings.HasPrefix(rel, pageServicePath) {
		return false
	}
	if !mobileLibraryLocal(w, r) {
		return true
	}
	if o := r.Header.Get("Origin"); o != "" && o != "null" {
		http.Error(w, "forbidden", 403)
		return true
	}
	port := p.servicePort()
	if port == 0 {
		http.NotFound(w, r)
		return true
	}
	root := plugin.Target(p.Spec)
	base := pluginPagePrefix + p.token + "/" + pageServicePath
	part := strings.TrimPrefix(rel, pageServicePath)
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	own := strings.Join(ownSources(r, base), " ")
	policy := "sandbox allow-scripts; default-src 'none'; script-src " + own + "; connect-src " + own + "; img-src " + own + " data:; style-src 'unsafe-inline' " + own + "; font-src " + own + "; frame-ancestors 'self'; base-uri 'none'; form-action 'none'"
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", policy)
	if strings.HasPrefix(part, "_data/") {
		if strings.TrimPrefix(part, "_data/") == "files" {
			mobileReferenceFiles(w, r, root)
			return true
		}
		http.NotFound(w, r)
		return true
	}
	if strings.HasPrefix(part, "_reference/") {
		mobileReference(w, r, root, strings.TrimPrefix(part, "_reference/"))
		return true
	}
	if strings.HasPrefix(part, "_gateway/") {
		mobilePageGateway(w, r, root, strings.TrimPrefix(part, "_gateway/"))
		return true
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "method not allowed", 405)
		return true
	}
	if part == "_runtime.js" {
		file, ok := plugin.FileIn(root, plugin.IOSPageScript)
		if !ok {
			http.NotFound(w, r)
			return true
		}
		code, err := os.ReadFile(file)
		if err != nil {
			http.NotFound(w, r)
			return true
		}
		trusted := plugin.IOSFingerprintVerified(root)
		options, _ := json.Marshal(map[string]any{"port": port, "reference": trusted})
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, "(function(options){\n"+mobilePageRuntime+"\nconst ready=start(function(module,exports,require){\n")
		w.Write(code)
		io.WriteString(w, "\n}); ready.catch(fail);})("+string(options)+");")
		return true
	}
	ui := filepath.Join(root, "dist", "ui")
	if _, ok := plugin.FileIn(root, "dist/ui/index.html"); !ok {
		ui = p.dir
	} else if part == "ui" {
		part = "index.html"
	}
	if part == "" || part == "index.html" {
		file, ok := plugin.FileIn(ui, "index.html")
		if !ok {
			http.NotFound(w, r)
			return true
		}
		data, err := os.ReadFile(file)
		if err != nil {
			http.NotFound(w, r)
			return true
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		html := string(data)
		script := `<script src="./_runtime.js"></script>`
		if i := strings.Index(html, "<head>"); i >= 0 {
			html = html[:i+6] + script + html[i+6:]
		} else {
			html = script + html
		}
		io.WriteString(w, html)
		return true
	}
	file, ok := plugin.FileIn(ui, part)
	if !ok {
		http.NotFound(w, r)
		return true
	}
	f, err := os.Open(file)
	if err != nil {
		http.NotFound(w, r)
		return true
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return true
	}
	servedAs(w, file)
	http.ServeContent(w, r, filepath.Base(file), st.ModTime(), f)
	return true
}

func mobilePageGateway(w http.ResponseWriter, r *http.Request, root, endpoint string) {
	if !plugin.IOSFingerprintVerified(root) {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodOptions {
		switch endpoint {
		case "v1/models", "v1/magpie/quotas", "v1/magpie/route":
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET")
		case "v1/chat/completions", "v1/responses", "v1/messages":
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Magpie-Page, X-Magpie-Session, X-Magpie-Account, Anthropic-Version, Anthropic-Beta, Accept")
			w.Header().Set("Access-Control-Allow-Methods", "POST")
		default:
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	switch endpoint {
	case "v1/models", "v1/magpie/quotas", "v1/magpie/route":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
	case "v1/chat/completions", "v1/responses", "v1/messages":
		if r.Method != http.MethodPost || r.Header.Get("X-Magpie-Page") != "fingerprint" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	target := "http://127.0.0.1:" + gateway.Port() + "/" + endpoint
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	var body io.Reader
	if r.Method == http.MethodPost {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16384))
		if err != nil {
			http.Error(w, "request body is too large or incomplete", http.StatusRequestEntityTooLarge)
			return
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	for _, name := range []string{"X-Magpie-Account", "X-Magpie-Session", "Anthropic-Version", "Anthropic-Beta", "Accept"} {
		if value := r.Header.Get(name); value != "" {
			req.Header.Set(name, value)
		}
	}
	if r.Method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	modelDirectory := endpoint == "v1/models"
	span := iosBeginDiagnostic("model_directory")
	modelOutcome := "completed"
	modelStatus := 0
	if modelDirectory {
		defer func() { span.finish(modelOutcome, modelStatus) }()
	}
	resp, err := client.Do(req)
	if err != nil {
		if modelDirectory {
			modelOutcome = "network_failure"
		}
		http.Error(w, "local gateway unavailable", 502)
		return
	}
	defer resp.Body.Close()
	modelStatus = resp.StatusCode
	if modelDirectory && (resp.StatusCode < 200 || resp.StatusCode >= 300) {
		modelOutcome = "http_status"
	}
	for _, key := range []string{"Content-Type", "X-Magpie-Provider", "X-Magpie-Model"} {
		w.Header().Set(key, resp.Header.Get(key))
	}
	w.Header().Set("Access-Control-Expose-Headers", "X-Magpie-Provider,X-Magpie-Model")
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, io.LimitReader(resp.Body, 8<<20)); err != nil && modelDirectory {
		modelOutcome = "response_failure"
	}
}

const mobilePageRuntime = `
const mod={exports:{}}, nativeFetch=window.fetch.bind(window), base=new URL('./',location.href), servers=new Map(), files=new Map(), process={env:{},platform:'ios'}, enc=new TextEncoder(), dec=new TextDecoder()
const fail=err=>{const el=document.createElement('p');el.textContent='页面服务不可用: '+err.message;document.documentElement.append(el)}
class Buffer extends Uint8Array {
 static from(v){return new Buffer(typeof v==='string'?enc.encode(v):v)}
 static alloc(n){return new Buffer(n)}
 static concat(list){const b=new Buffer(list.reduce((n,x)=>n+x.length,0));let p=0;for(const x of list){b.set(x,p);p+=x.length}return b}
 toString(t){return t==='hex'?Array.from(this,x=>x.toString(16).padStart(2,'0')).join(''):t==='base64'?btoa(String.fromCharCode(...this)):dec.decode(this)}
 readUInt32LE(p=0){return new DataView(this.buffer,this.byteOffset).getUint32(p,true)}
 writeUInt32LE(n,p=0){new DataView(this.buffer,this.byteOffset).setUint32(p,n,true)}
}
const token=crypto.getRandomValues(new Buffer(32)).toString('hex'), rand=n=>crypto.getRandomValues(new Buffer(n)), query=new URLSearchParams(location.search)
window.__FINGERPRINT__={token,initialProvider:query.get('provider')||'',theme:query.get('theme')||'',lang:query.get('lang')||''}
const path={join:(...xs)=>xs.join('/').replace(/\/+/g,'/'),dirname:x=>x.slice(0,x.lastIndexOf('/')),extname:x=>x.slice(x.lastIndexOf('.')),isAbsolute:x=>x.startsWith('/'),relative:(a,b)=>b.slice(a.length+1)}
path.resolve=path.join
function read(p){if(!files.has(p))throw Object.assign(Error('Missing file'),{code:'ENOENT'});return files.get(p)}
const dataPath=p=>{const value=String(p);if(value==='/data')return '.';if(!value.startsWith('/data/'))throw Error('Plugin data path is outside /data');const name=value.slice(6);if(!name||name.split('/').some(x=>!x||x==='.'||x==='..'||x.includes('\\')||x.includes(':')))throw Error('Plugin data path is invalid');return name}
const dataReference=p=>options.reference&&String(p)==='/data/reference.bin'
const dataTemp=p=>options.reference&&/^\/data\/reference(?:-refresh-[a-zA-Z0-9-]+)?\.bin(?:\.tmp-[0-9a-f]{16})?$/.test(String(p))&&!dataReference(p)
const dataRequest=async(method,body)=>{const response=await nativeFetch(new URL('_reference/cache',base),{method,credentials:'omit',headers:body||method==='PATCH'?{'Content-Type':'application/octet-stream','X-Magpie-Page':'fingerprint'}:{},body});if(!response.ok)throw Object.assign(Error((await response.text()).trim()||('Reference storage request failed with HTTP '+response.status)),{code:response.status===404?'ENOENT':'EIO'});return response}
const pageDataBase64=bytes=>{let value='';for(let i=0;i<bytes.length;i+=32768)value+=String.fromCharCode(...bytes.subarray(i,i+32768));return btoa(value)}
const pageDataCall=async(operation,p,destination,data)=>{const bytes=data==null?new Uint8Array():Buffer.from(data);const response=await nativeFetch(new URL('_data/files',base),{method:'POST',credentials:'omit',headers:{'Content-Type':'application/json','X-Magpie-Page':'storage'},body:JSON.stringify({operation,path:dataPath(p),destination:destination?dataPath(destination):'',data:bytes.length?pageDataBase64(bytes):''})});let result={};try{result=await response.json()}catch{};if(!response.ok)throw Object.assign(Error(result.error||response.statusText),{code:response.status===404?'ENOENT':response.status===413?'EFBIG':response.status===403?'EACCES':'EIO'});return result.value??''}
const pageDataHex=raw=>{const bytes=new Uint8Array(raw.length/2);for(let i=0;i<bytes.length;i++)bytes[i]=parseInt(raw.slice(i*2,i*2+2),16);return new Buffer(bytes)}
const fs={
 mkdir:async p=>pageDataCall('mkdir',p),
 readdir:async p=>JSON.parse(await pageDataCall('readdir',p)).map(x=>x.name),
 readFile:async(p,t)=>{if(dataReference(p)){const r=await dataRequest('GET');const b=new Buffer(await r.arrayBuffer());return t?dec.decode(b):b}if(dataTemp(p))return t?read(p).toString():read(p);return t?dec.decode(pageDataHex(await pageDataCall('read',p))):pageDataHex(await pageDataCall('read',p))},
 writeFile:async(p,v)=>{const b=Buffer.from(v);if(dataReference(p)){await dataRequest('POST',b);return}if(dataTemp(p)){files.set(p,b);return}await pageDataCall('write',p,'',b)},
 rename:async(a,b)=>{if(dataTemp(a)&&dataReference(b)){await dataRequest('POST',read(a));files.delete(a);return}if(dataReference(a)||dataReference(b))return;if(dataTemp(a)){files.set(b,read(a));files.delete(a);return}await pageDataCall('rename',a,b)},
 access:async p=>{if(dataReference(p)){await dataRequest('HEAD');return}if(dataTemp(p))return read(p);return pageDataCall('access',p)},
 stat:async p=>{if(dataReference(p)){const r=await dataRequest('HEAD');return {size:Number(r.headers.get('content-length')||0),mtimeMs:Number(r.headers.get('x-magpie-modified')||0)}}if(dataTemp(p))return {size:read(p).length,mtimeMs:Date.now()};return JSON.parse(await pageDataCall('stat',p))},
 unlink:async p=>{if(dataReference(p))return;if(dataTemp(p))return files.delete(p);return pageDataCall('unlink',p)},
 rm:async p=>{if(dataReference(p))return;if(dataTemp(p))return files.delete(p);return pageDataCall('rm',p)},
 utimes:async p=>{if(dataReference(p))await dataRequest('PATCH')}
}
const sha256=value=>{
 const input=typeof value==='string'?enc.encode(value):new Uint8Array(value), size=((input.length+9+63)>>6)<<6, data=new Uint8Array(size), k=[0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2];let h=[0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19]
 data.set(input);data[input.length]=128;const bits=input.length*8;data[size-8]=Math.floor(bits/0x100000000)>>>24;data[size-7]=Math.floor(bits/0x100000000)>>>16;data[size-6]=Math.floor(bits/0x100000000)>>>8;data[size-5]=Math.floor(bits/0x100000000);data[size-4]=bits>>>24;data[size-3]=bits>>>16;data[size-2]=bits>>>8;data[size-1]=bits
 for(let offset=0;offset<size;offset+=64){const w=new Uint32Array(64);for(let i=0;i<16;i++)w[i]=new DataView(data.buffer,offset).getUint32(i*4);for(let i=16;i<64;i++){const x=w[i-15],y=w[i-2],sx=(x>>>7|x<<25)^(x>>>18|x<<14)^(x>>>3),sy=(y>>>17|y<<15)^(y>>>19|y<<13)^(y>>>10);w[i]=(w[i-16]+sx+w[i-7]+sy)>>>0}let [a,b,c,d,e,f,g,j]=h;for(let i=0;i<64;i++){const s1=(e>>>6|e<<26)^(e>>>11|e<<21)^(e>>>25|e<<7), ch=(e&f)^(~e&g), t1=(j+s1+ch+k[i]+w[i])>>>0, s0=(a>>>2|a<<30)^(a>>>13|a<<19)^(a>>>22|a<<10), maj=(a&b)^(a&c)^(b&c), t2=(s0+maj)>>>0;[j,g,f,e,d,c,b,a]=[g,f,e,(d+t1)>>>0,c,b,a,(t1+t2)>>>0]}h=h.map((x,i)=>(x+[a,b,c,d,e,f,g,j][i])>>>0)}return h.map(x=>x.toString(16).padStart(8,'0')).join('')
}
const serviceHash=algorithm=>{if(algorithm!=='sha256')throw Error('Unsupported page service digest');const parts=[];const hash={update:part=>{parts.push(typeof part==='string'?enc.encode(part):new Uint8Array(part));return hash},digest:encoding=>{if(encoding!=='hex')throw Error('Unsupported page service digest encoding');return sha256(Buffer.concat(parts))}};return hash}
const serviceHmac=(algorithm,key)=>{if(algorithm!=='sha256')throw Error('Unsupported page service digest');let secret=typeof key==='string'?enc.encode(key):new Uint8Array(key);const fromHex=value=>{const out=new Uint8Array(value.length/2);for(let i=0;i<out.length;i++)out[i]=parseInt(value.slice(i*2,i*2+2),16);return out};if(secret.length>64)secret=fromHex(sha256(secret));const block=new Uint8Array(64);block.set(secret);const innerPad=new Uint8Array(64),outerPad=new Uint8Array(64);for(let i=0;i<64;i++){innerPad[i]=block[i]^0x36;outerPad[i]=block[i]^0x5c}const parts=[];const hash={update:part=>{parts.push(typeof part==='string'?enc.encode(part):new Uint8Array(part));return hash},digest:encoding=>{const message=Buffer.concat(parts),inner=new Uint8Array(64+message.length);inner.set(innerPad);inner.set(message,64);const innerDigest=fromHex(sha256(inner)),outer=new Uint8Array(96);outer.set(outerPad);outer.set(innerDigest,64);const result=sha256(outer);if(encoding==='hex')return result;if(encoding==='base64')return Buffer.from(fromHex(result)).toString('base64');if(encoding==null)return Buffer.from(fromHex(result));throw Error('Unsupported page service digest encoding')}};return hash}

const load=id=>{
 switch(id.replace(/^node:/,'')){
 case 'fs/promises':return fs
 case 'fs':return {promises:fs,readFileSync:read,mkdirSync(){},rmSync(){}}
 case 'os':return {homedir:()=>'/data'}
 case 'path':return path
 case 'util':return {stripVTControlCharacters:x=>x}
 case 'buffer':return {Buffer}
 case 'crypto':return {createHash:serviceHash,createHmac:serviceHmac,randomBytes:n=>{const b=rand(n);if(n===32&&!servers.size)serviceToken=b.toString('hex');return b},randomUUID:()=>crypto.randomUUID(),timingSafeEqual:(a,b)=>a.length===b.length&&a.every((x,i)=>x===b[i])}
 default:throw Error('不支持的页面模块: '+id)
 }
}
let serviceToken=token
const Bun={sleep:n=>new Promise(r=>setTimeout(r,n)),serve:cfg=>{const port=cfg.port||48000+servers.size;servers.set(port,cfg.fetch);return {port,url:new URL('http://127.0.0.1:'+port),stop:()=>servers.delete(port)}}}
const setInterval=(fn,n)=>{const id=window.setInterval(fn,n);return {unref(){},valueOf:()=>id}}
const servicePort=Number(options.port)
async function requestInit(input,init){
 if(!(input instanceof Request))return init
 const req=new Request(input,init)
 return {method:req.method,headers:req.headers,signal:req.signal,body:req.body===null?undefined:await req.arrayBuffer()}
}
async function call(port,suffix,init){
 const handler=servers.get(port);if(!handler)throw Error('Service not started')
 const req=new Request('http://127.0.0.1:'+port+suffix,init)
 if(req.signal.aborted)throw req.signal.reason||new DOMException('Aborted','AbortError')
 const headers=new Headers(req.headers);headers.set('host','127.0.0.1:'+port)
 Object.defineProperty(req,'headers',{value:headers})
 return handler(req)
}
async function fetch(input,init={}){
 const url=new URL(input.url||input,base)
 if(url.protocol==='http:'&&url.hostname==='127.0.0.1'&&servers.has(Number(url.port)))return call(Number(url.port),url.pathname+url.search,await requestInit(input,init))
 if(url.origin==='http://127.0.0.1:'+servicePort)throw Error('Not ready')
 if(url.origin==='http://127.0.0.1:3425'){
  init=await requestInit(input,init)
  const method=String(init.method||'GET').toUpperCase()
  if(method!=='GET'&&method!=='POST')throw Error('Unsupported method')
  const headers=new Headers()
  if(method==='POST'){
   const original=new Headers(init.headers)
   for(const key of ['X-Magpie-Account','X-Magpie-Session','Anthropic-Version','Anthropic-Beta','Accept'])if(original.has(key))headers.set(key,original.get(key))
   headers.set('X-Magpie-Page','fingerprint')
   headers.set('Content-Type','application/json')
  }
  return nativeFetch(new URL('_gateway'+url.pathname+url.search,base),{method,credentials:'omit',redirect:'error',signal:init.signal,headers,body:method==='POST'?init.body:undefined})
 }
 if(url.href.startsWith('https://lm.ikale.io/data/')||url.href.startsWith('https://cdn.jsdmirror.com/npm/lmfpd-data@latest/')){
  const primary=url.origin==='https://lm.ikale.io',prefix=primary?'/data/':'/npm/lmfpd-data@latest/',part=url.pathname.startsWith(prefix)?url.pathname.slice(prefix.length):''
  if(!part||part.includes('..'))throw Error('Invalid reference data path')
  const response=await nativeFetch(new URL('_reference/'+(primary?'primary/':'mirror/')+part+url.search,base),{method:'GET',signal:init.signal,credentials:'omit',redirect:'error'})
  if(!response.ok)throw Error((await response.text())||('Reference data request failed with HTTP '+response.status))
  return response
 }
 throw Error('Unsupported request')
}
window.fetch=async(input,init={})=>{
 const u=new URL(input.url||input,base)
 if(u.origin!==base.origin)return nativeFetch(input,init)
 const path=u.pathname.startsWith(base.pathname)?'/'+u.pathname.slice(base.pathname.length):u.pathname
 if(!path.startsWith('/api/'))return nativeFetch(input,init)
 await ready
 init=await requestInit(input,init)
 return call(servicePort,path+u.search,{...init,headers:{...Object.fromEntries(new Headers(init.headers)),authorization:'Bearer '+serviceToken}})
}
async function start(evaluate){
 evaluate(mod,mod.exports,load)
 const entry=mod.exports.default||mod.exports
 let server=entry.server||entry
 if(typeof server!=='function'&&!mod.exports.default){
  const choices=new Set(Object.values(mod.exports).map(v=>v?.server||v).filter(v=>typeof v==='function'))
  if(choices.size===1)server=choices.values().next().value
 }
 if(typeof server!=='function')throw Error('未找到唯一的页面服务入口')
 await server({}, {...options,port:servicePort,dataDir:'/data',gateway:'http://127.0.0.1:3425',uiDir:'/package/dist/ui'})
}
`
