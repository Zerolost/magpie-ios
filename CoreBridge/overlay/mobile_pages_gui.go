package gui

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
	if plugin.IOSFingerprintVerified(root) {
		policy = strings.Replace(policy, "connect-src "+own, "connect-src "+own+" https://lm.ikale.io/data/ https://cdn.jsdmirror.com/npm/lmfpd-data@latest/", 1)
	}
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
		options, _ := json.Marshal(map[string]any{"port": port})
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
	switch endpoint {
	case "v1/models", "v1/magpie/quotas", "v1/magpie/route":
		if r.Method != "GET" {
			http.Error(w, "method not allowed", 405)
			return
		}
	case "v1/chat/completions", "v1/responses", "v1/messages":
		if r.Method != "POST" || r.Header.Get("X-Magpie-Page") != "fingerprint" {
			if r.Method == "OPTIONS" {
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Magpie-Page")
				w.Header().Set("Access-Control-Allow-Methods", "POST")
				w.WriteHeader(204)
				return
			}
			http.Error(w, "forbidden", 403)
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
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target, http.MaxBytesReader(w, r.Body, 16384))
	if err != nil {
		http.Error(w, "bad request", 400)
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
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, "local gateway unavailable", 502)
		return
	}
	defer resp.Body.Close()
	for _, key := range []string{"Content-Type", "X-Magpie-Provider", "X-Magpie-Model"} {
		w.Header().Set(key, resp.Header.Get(key))
	}
	w.Header().Set("Access-Control-Expose-Headers", "X-Magpie-Provider,X-Magpie-Model")
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, io.LimitReader(resp.Body, 8<<20))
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
const dataReference=p=>String(p)==='/data/reference.bin'
const dataTemp=p=>/^\/data\/(?:reference\.bin\.tmp-[0-9a-f]{16}|reference-refresh-[^/]+\.bin)$/.test(String(p))
const dataRequest=async(method,body)=>{const response=await nativeFetch(new URL('_reference/cache',base),{method,credentials:'omit',headers:body||method==='PATCH'?{'Content-Type':'application/octet-stream','X-Magpie-Page':'fingerprint'}:{},body});if(!response.ok)throw Object.assign(Error(await response.text()),{code:response.status===404?'ENOENT':'EIO'});return response}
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
const identity=rand(32).toString('hex')
const load=id=>{
 switch(id.replace(/^node:/,'')){
 case 'fs/promises':return fs
 case 'fs':return {promises:fs,readFileSync:read,mkdirSync(){},rmSync(){}}
 case 'os':return {homedir:()=>'/data'}
 case 'path':return path
 case 'util':return {stripVTControlCharacters:x=>x}
 case 'buffer':return {Buffer}
 case 'crypto':return {randomBytes:n=>{const b=rand(n);if(n===32&&!servers.size)serviceToken=b.toString('hex');return b},randomUUID:()=>crypto.randomUUID(),timingSafeEqual:(a,b)=>a.length===b.length&&a.every((x,i)=>x===b[i]),createHmac:()=>({update:()=>({digest:()=>identity})})}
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
  const headers=Object.fromEntries(new Headers(init.headers))
  if(method==='POST')headers['X-Magpie-Page']='fingerprint'
  return nativeFetch(new URL('_gateway'+url.pathname,base),{method,credentials:'omit',signal:init.signal,headers,body:method==='POST'?init.body:undefined})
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
