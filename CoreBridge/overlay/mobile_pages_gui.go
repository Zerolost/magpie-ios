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

const mobileFingerprintShell = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="color-scheme" content="light dark"><title>Fingerprint</title></head><body><p role="status" data-service-status>正在加载 Fingerprint…</p><script crossorigin="anonymous" src="./_runtime.js"></script></body></html>`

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
	if plugin.IOSHostedModule(root) {
		mobileModuleHTTP(w, r, p, root, part, port)
		return true
	}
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
		packageFiles, err := mobilePagePackageFiles(root)
		if err != nil {
			http.Error(w, "page service unavailable", http.StatusInternalServerError)
			return true
		}
		options, _ := json.Marshal(map[string]any{"port": port, "reference": trusted, "files": packageFiles, "env": map[string]string{"MAGPIE_ADDR": "127.0.0.1:3425"}})
		h.Set("Content-Type", "text/javascript; charset=utf-8")
		io.WriteString(w, "(function(options){\n"+mobilePageRuntime+"\nconst ready=start(function(module,exports,require){\n")
		w.Write(code)
		io.WriteString(w, "\n}); ready.then(render).catch(fail);})("+string(options)+");")
		return true
	}
	ui := filepath.Join(root, "dist", "ui")
	if _, ok := plugin.FileIn(root, "dist/ui/index.html"); !ok {
		ui = filepath.Join(root, "ui")
		if _, ok := plugin.FileIn(root, "ui/index.html"); !ok {
			ui = filepath.Join(root, "static")
			if _, ok := plugin.FileIn(root, "static/index.html"); !ok {
				ui = root
			}
		}
	}
	if part == "ui" {
		part = "index.html"
	}
	if part == "" || part == "index.html" {
		file, ok := plugin.FileIn(ui, "index.html")
		if !ok {
			http.NotFound(w, r)
			return true
		}
		if plugin.IOSFingerprintVerified(root) {
			h.Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, mobileFingerprintShell)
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
	if modelDirectory && resp.StatusCode == http.StatusOK {
		raw, err := io.ReadAll(io.LimitReader(resp.Body, (8<<20)+1))
		var catalog struct {
			Data []json.RawMessage `json:"data"`
		}
		if err != nil || len(raw) > 8<<20 || json.Unmarshal(raw, &catalog) != nil || catalog.Data == nil {
			modelOutcome = "invalid_response"
			http.Error(w, "invalid model directory", http.StatusBadGateway)
			return
		}
		if len(catalog.Data) == 0 {
			modelOutcome = "empty_response"
		}
		if _, err := w.Write(raw); err != nil {
			modelOutcome = "response_failure"
		}
		return
	}
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, io.LimitReader(resp.Body, 8<<20)); err != nil && modelDirectory {
		modelOutcome = "response_failure"
	}
}

const mobilePageRuntime = `
const mod={exports:{}}, nativeFetch=window.fetch.bind(window), base=new URL('./',location.href), servers=new Map(), files=new Map(), process={env:options.env||{},platform:'ios',cwd:()=>'/data',argv:['node']}, enc=new TextEncoder(), dec=new TextDecoder()
const fail=err=>{
  const status=document.querySelector?.('[data-service-status]')||document.createElement('p')
  status.setAttribute?.('role','alert')
  status.textContent='页面服务不可用：'+(err?.message||'请重新打开页面')
  if(!status.isConnected)document.documentElement.append(status)
}
if(!globalThis.AbortController){globalThis.AbortController=class{constructor(){const signal={aborted:false,reason:undefined,listeners:[],addEventListener(name,fn){if(name==='abort')this.listeners.push(fn)},removeEventListener(name,fn){if(name==='abort')this.listeners=this.listeners.filter(item=>item!==fn)}};this.signal=signal}abort(reason){if(this.signal.aborted)return;this.signal.aborted=true;this.signal.reason=reason||new Error('Aborted');for(const fn of this.signal.listeners)fn({type:'abort',target:this.signal})}}}
if(!globalThis.AbortSignal)globalThis.AbortSignal={timeout(ms){const controller=new AbortController();setTimeout(()=>controller.abort(new Error('Timed out')),ms);return controller.signal}}
else if(typeof AbortSignal.timeout!=='function')AbortSignal.timeout=ms=>{const controller=new AbortController();setTimeout(()=>controller.abort(new Error('Timed out')),ms);return controller.signal}
const decodeBase64=value=>{const text=String(value).replace(/-/g,'+').replace(/_/g,'/'), padded=text+'='.repeat((4-text.length%4)%4), raw=atob(padded), bytes=new Uint8Array(raw.length);for(let i=0;i<raw.length;i++)bytes[i]=raw.charCodeAt(i);return bytes}
class Buffer extends Uint8Array {
 static from(v,encoding){if(typeof v==='string'){if(encoding==='hex'){const out=new Buffer(Math.floor(v.length/2));for(let i=0;i<out.length;i++)out[i]=parseInt(v.slice(i*2,i*2+2),16);return out}if(encoding==='base64'||encoding==='base64url')return new Buffer(decodeBase64(v));return new Buffer(enc.encode(v))}if(v instanceof ArrayBuffer)return new Buffer(new Uint8Array(v));return new Buffer(v||0)}
 static alloc(n){return new Buffer(n)}
 static byteLength(v,encoding){return Buffer.from(v,encoding).length}
 static isBuffer(v){return v instanceof Buffer}
 static concat(list){const b=new Buffer(list.reduce((n,x)=>n+x.length,0));let p=0;for(const x of list){b.set(x,p);p+=x.length}return b}
 toString(t){if(t==='hex')return Array.from(this,x=>x.toString(16).padStart(2,'0')).join('');if(t==='base64'||t==='base64url'){let value='';for(let i=0;i<this.length;i+=32768)value+=String.fromCharCode(...this.subarray(i,i+32768));const out=btoa(value);return t==='base64url'?out.replaceAll('+','-').replaceAll('/','_').replace(/=+$/,''):out}return dec.decode(this)}
 readUInt32LE(p=0){return new DataView(this.buffer,this.byteOffset).getUint32(p,true)}
 writeUInt32LE(n,p=0){new DataView(this.buffer,this.byteOffset).setUint32(p,n,true)}
}
const packageFiles=new Map(Object.entries(options.files||{}).map(([name,value])=>['/package/'+name,Buffer.from(value,'base64')]))
const rand=n=>crypto.getRandomValues(new Buffer(n))
const path={join:(...xs)=>{const out=[];for(const part of xs.join('/').split('/')){if(!part||part==='.')continue;if(part==='..')out.pop();else out.push(part)}return (xs.join('/').startsWith('/')?'/':'')+out.join('/')},dirname:x=>{const value=String(x),i=value.lastIndexOf('/');return i<0?'.':value.slice(0,i)||'/'},basename:x=>String(x).slice(String(x).lastIndexOf('/')+1),extname:x=>{const name=String(x).slice(String(x).lastIndexOf('/')+1),i=name.lastIndexOf('.');return i<0?'':name.slice(i)},isAbsolute:x=>String(x).startsWith('/'),relative:(a,b)=>String(b).slice(String(a).length+1),sep:'/'}
path.resolve=(...xs)=>path.join(...xs)
const packageRead=p=>{const key=String(p);if(!packageFiles.has(key))throw Object.assign(Error('Missing package file'),{code:'ENOENT'});return packageFiles.get(key)}
function read(p){if(packageFiles.has(String(p)))return packageRead(p);if(!files.has(p))throw Object.assign(Error('Missing file'),{code:'ENOENT'});return files.get(p)}
const dataPath=p=>{const value=String(p);if(value==='/data')return '.';if(!value.startsWith('/data/'))throw Error('Plugin data path is outside /data');const name=value.slice(6);if(!name||name.split('/').some(x=>!x||x==='.'||x==='..'||x.includes('\\')||x.includes(':')))throw Error('Plugin data path is invalid');return name}
const dataReference=p=>options.reference&&String(p)==='/data/reference.bin'
const dataTemp=p=>options.reference&&/^\/data\/reference(?:-refresh-[a-zA-Z0-9-]+)?\.bin(?:\.tmp-[0-9a-f]{16})?$/.test(String(p))&&!dataReference(p)
const dataRequest=async(method,body)=>{const response=await nativeFetch(new URL('_reference/cache',base),{method,credentials:'omit',headers:body||method==='PATCH'?{'Content-Type':'application/octet-stream','X-Magpie-Page':'fingerprint'}:{},body});if(!response.ok)throw Object.assign(Error((await response.text()).trim()||('Reference storage request failed with HTTP '+response.status)),{code:response.status===404?'ENOENT':'EIO'});return response}
const pageDataBase64=bytes=>{let value='';for(let i=0;i<bytes.length;i+=32768)value+=String.fromCharCode(...bytes.subarray(i,i+32768));return btoa(value)}
const pageDataCall=async(operation,p,destination,data)=>{const bytes=data==null?new Uint8Array():Buffer.from(data);const response=await nativeFetch(new URL('_data/files',base),{method:'POST',credentials:'omit',headers:{'Content-Type':'application/json','X-Magpie-Page':'storage'},body:JSON.stringify({operation,path:dataPath(p),destination:destination?dataPath(destination):'',data:bytes.length?pageDataBase64(bytes):''})});let result={};try{result=await response.json()}catch{};if(!response.ok)throw Object.assign(Error(result.error||response.statusText),{code:response.status===404?'ENOENT':response.status===413?'EFBIG':response.status===403?'EACCES':'EIO'});return result.value??''}
const pageDataHex=raw=>{const bytes=new Uint8Array(raw.length/2);for(let i=0;i<bytes.length;i++)bytes[i]=parseInt(raw.slice(i*2,i*2+2),16);return new Buffer(bytes)}
const fs={
 mkdir:async p=>pageDataCall('mkdir',p),
 readdir:async p=>packageFiles.has(String(p))?[]:JSON.parse(await pageDataCall('readdir',p)).map(x=>x.name),
 readFile:async(p,t)=>{if(packageFiles.has(String(p))){const b=packageRead(p);return typeof t==='string'||t?.encoding?dec.decode(b):b}if(dataReference(p)){const r=await dataRequest('GET');const b=new Buffer(await r.arrayBuffer());return t?dec.decode(b):b}if(dataTemp(p))return t?read(p).toString():read(p);return t?dec.decode(pageDataHex(await pageDataCall('read',p))):pageDataHex(await pageDataCall('read',p))},
 writeFile:async(p,v)=>{const b=Buffer.from(v);if(dataReference(p)){await dataRequest('POST',b);return}if(dataTemp(p)){files.set(p,b);return}await pageDataCall('write',p,'',b)},
 rename:async(a,b)=>{if(dataTemp(a)&&dataReference(b)){await dataRequest('POST',read(a));files.delete(a);return}if(dataReference(a)||dataReference(b))return;if(dataTemp(a)){files.set(b,read(a));files.delete(a);return}await pageDataCall('rename',a,b)},
 access:async p=>{if(packageFiles.has(String(p)))return;if(dataReference(p)){await dataRequest('HEAD');return}if(dataTemp(p))return read(p);return pageDataCall('access',p)},
 stat:async p=>{if(packageFiles.has(String(p)))return {size:packageRead(p).length,mtimeMs:0};if(dataReference(p)){const r=await dataRequest('HEAD');return {size:Number(r.headers.get('content-length')||0),mtimeMs:Number(r.headers.get('x-magpie-modified')||0)}}if(dataTemp(p))return {size:read(p).length,mtimeMs:Date.now()};return JSON.parse(await pageDataCall('stat',p))},
 unlink:async p=>{if(packageFiles.has(String(p)))throw Object.assign(Error('Permission denied'),{code:'EACCES'});if(dataReference(p))return;if(dataTemp(p))return files.delete(p);return pageDataCall('unlink',p)},
 rm:async p=>{if(packageFiles.has(String(p)))throw Object.assign(Error('Permission denied'),{code:'EACCES'});if(dataReference(p))return;if(dataTemp(p))return files.delete(p);return pageDataCall('rm',p)},
 utimes:async p=>{if(dataReference(p))await dataRequest('PATCH')}
}
const pageDescriptors=new Map(), pageDescriptorNext={value:10}
const pagePathValue=p=>String(p instanceof URL?p.pathname:p)
const pageFSExists=p=>packageFiles.has(pagePathValue(p))||files.has(pagePathValue(p))
const pageFSReadSync=(p,encoding)=>{const value=read(pagePathValue(p));return encoding?dec.decode(value):value}
const pageFSStatSync=p=>{const value=pagePathValue(p);if(packageFiles.has(value))return {size:packageRead(value).length,mtimeMs:0,isFile:()=>true,isDirectory:()=>false};if(files.has(value))return {size:files.get(value).length,mtimeMs:Date.now(),isFile:()=>true,isDirectory:()=>false};throw Object.assign(Error('Missing file'),{code:'ENOENT'})}
const pageFSOpenSync=(p,flags)=>{const value=pagePathValue(p);if(flags==='wx'&&!pageFSExists(value))files.set(value,new Buffer(0));const data=read(value);const fd=pageDescriptorNext.value++;pageDescriptors.set(fd,{data,value,pos:0,writable:flags==='wx'||String(flags).includes('w')});return fd}
const pageFSReadSyncFD=(fd,target,offset,length,position)=>{const item=pageDescriptors.get(fd);if(!item)throw Object.assign(Error('Bad file descriptor'),{code:'EBADF'});const start=position==null?item.pos:Math.max(0,Number(position));const n=Math.min(Number(length),item.data.length-start);if(n>0)target.set(item.data.subarray(start,start+n),Number(offset));if(position==null)item.pos=start+Math.max(0,n);return Math.max(0,n)}
const pageFSWriteSyncFD=(fd,source,offset=0,length=source.length,position)=>{const item=pageDescriptors.get(fd);if(!item||!item.writable)throw Object.assign(Error('Bad file descriptor'),{code:'EBADF'});const start=position==null?item.pos:Math.max(0,Number(position)),part=Buffer.from(source).subarray(Number(offset),Number(offset)+Number(length)),next=new Buffer(Math.max(item.data.length,start+part.length));next.set(item.data);next.set(part,start);item.data=next;if(item.value)files.set(item.value,next);if(position==null)item.pos=start+part.length;return part.length}
function pageIndex(value){
 if(!Number.isSafeInteger(value)||value<0)throw Object.assign(new RangeError('Invalid file range'),{code:'ERR_OUT_OF_RANGE'})
 return value
}
fs.open=async(p,flags='r')=>{
 if(flags!=='r'&&flags!==0)throw Object.assign(Error('Read-only file handle'),{code:'EACCES'})
 const name=pagePathValue(p)
 let bytes=await fs.readFile(name),cursor=0
 const active=()=>{if(!bytes)throw Object.assign(Error('File is closed'),{code:'EBADF'});return bytes}
 return {
  async read(buffer,offset=0,length,position=null){
   const value=active()
   if(!ArrayBuffer.isView(buffer)){
    const options=buffer??{}
    buffer=options.buffer??Buffer.alloc(16384)
    offset=options
   }
   if(!ArrayBuffer.isView(buffer))throw new TypeError('Expected a buffer')
   if(offset&&typeof offset==='object'){
    position=offset.position??null
    length=offset.length
    offset=offset.offset??0
   }
   pageIndex(offset)
   length=pageIndex(length??(buffer.byteLength-offset))
   if(offset+length>buffer.byteLength)throw Object.assign(new RangeError('Buffer overflow'),{code:'ERR_OUT_OF_RANGE'})
   const sequential=position==null||position===-1
   const start=sequential?cursor:pageIndex(position)
   const bytesRead=Math.max(0,Math.min(length,value.length-start))
   if(bytesRead)new Uint8Array(buffer.buffer,buffer.byteOffset+offset,bytesRead).set(value.subarray(start,start+bytesRead))
   if(sequential)cursor+=bytesRead
   return {bytesRead,buffer}
  },
  async stat(){return {size:active().length,isFile:()=>true,isDirectory:()=>false}},
  async close(){bytes=null}
 }
}
async function* pageReadStream(p,opts={}){
 const start=pageIndex(opts.start??0),end=opts.end==null||opts.end===Infinity?Infinity:pageIndex(opts.end)
 const size=pageIndex(opts.highWaterMark??65536)
 if(!size||start>end)throw Object.assign(new RangeError('Invalid stream range'),{code:'ERR_OUT_OF_RANGE'})
 const file=await fs.open(p,opts.flags??'r')
 try{
  const stop=Math.min((await file.stat()).size,end+1)
  for(let at=start;at<stop;){
   if(opts.signal?.aborted)throw opts.signal.reason||new Error('Aborted')
   const block=Buffer.alloc(Math.min(size,stop-at,1048576))
   const {bytesRead}=await file.read(block,0,block.length,at)
   if(!bytesRead)break
   yield bytesRead===block.length?block:block.subarray(0,bytesRead)
   at+=bytesRead
  }
 }finally{await file.close()}
}
const pageFSNode=Object.freeze({promises:fs,createReadStream:pageReadStream,existsSync:p=>pageFSExists(p),readFileSync:(p,o)=>pageFSReadSync(p,typeof o==='string'?o:o?.encoding),openSync:pageFSOpenSync,readSync:pageFSReadSyncFD,writeSync:pageFSWriteSyncFD,closeSync:fd=>pageDescriptors.delete(fd),fsyncSync:()=>{},chmodSync:()=>{},mkdirSync:()=>{},linkSync:(a,b)=>{files.set(String(b),Buffer.from(read(a)))},rmSync:p=>{files.delete(String(p))},statSync:pageFSStatSync,lstatSync:pageFSStatSync,constants:{F_OK:0,R_OK:4,W_OK:2,X_OK:1}})
const pageURLModule=Object.freeze({URL,URLSearchParams,fileURLToPath:value=>{const u=value instanceof URL?value:new URL(String(value));if(u.protocol!=='file:')throw Error('Invalid file URL');return decodeURIComponent(u.pathname)},pathToFileURL:value=>new URL('file://'+String(value).split('/').map(encodeURIComponent).join('/') )})
const pageOSModule=Object.freeze({homedir:()=>'/data',tmpdir:()=>'/data',platform:()=>process.platform,EOL:'\\n'})
const sha256=value=>{
 const input=typeof value==='string'?enc.encode(value):new Uint8Array(value), size=((input.length+9+63)>>6)<<6, data=new Uint8Array(size), k=[0x428a2f98,0x71374491,0xb5c0fbcf,0xe9b5dba5,0x3956c25b,0x59f111f1,0x923f82a4,0xab1c5ed5,0xd807aa98,0x12835b01,0x243185be,0x550c7dc3,0x72be5d74,0x80deb1fe,0x9bdc06a7,0xc19bf174,0xe49b69c1,0xefbe4786,0x0fc19dc6,0x240ca1cc,0x2de92c6f,0x4a7484aa,0x5cb0a9dc,0x76f988da,0x983e5152,0xa831c66d,0xb00327c8,0xbf597fc7,0xc6e00bf3,0xd5a79147,0x06ca6351,0x14292967,0x27b70a85,0x2e1b2138,0x4d2c6dfc,0x53380d13,0x650a7354,0x766a0abb,0x81c2c92e,0x92722c85,0xa2bfe8a1,0xa81a664b,0xc24b8b70,0xc76c51a3,0xd192e819,0xd6990624,0xf40e3585,0x106aa070,0x19a4c116,0x1e376c08,0x2748774c,0x34b0bcb5,0x391c0cb3,0x4ed8aa4a,0x5b9cca4f,0x682e6ff3,0x748f82ee,0x78a5636f,0x84c87814,0x8cc70208,0x90befffa,0xa4506ceb,0xbef9a3f7,0xc67178f2];let h=[0x6a09e667,0xbb67ae85,0x3c6ef372,0xa54ff53a,0x510e527f,0x9b05688c,0x1f83d9ab,0x5be0cd19]
 data.set(input);data[input.length]=128;const bits=input.length*8;data[size-8]=Math.floor(bits/0x100000000)>>>24;data[size-7]=Math.floor(bits/0x100000000)>>>16;data[size-6]=Math.floor(bits/0x100000000)>>>8;data[size-5]=Math.floor(bits/0x100000000);data[size-4]=bits>>>24;data[size-3]=bits>>>16;data[size-2]=bits>>>8;data[size-1]=bits
 for(let offset=0;offset<size;offset+=64){const w=new Uint32Array(64);for(let i=0;i<16;i++)w[i]=new DataView(data.buffer,offset).getUint32(i*4);for(let i=16;i<64;i++){const x=w[i-15],y=w[i-2],sx=(x>>>7|x<<25)^(x>>>18|x<<14)^(x>>>3),sy=(y>>>17|y<<15)^(y>>>19|y<<13)^(y>>>10);w[i]=(w[i-16]+sx+w[i-7]+sy)>>>0}let [a,b,c,d,e,f,g,j]=h;for(let i=0;i<64;i++){const s1=(e>>>6|e<<26)^(e>>>11|e<<21)^(e>>>25|e<<7), ch=(e&f)^(~e&g), t1=(j+s1+ch+k[i]+w[i])>>>0, s0=(a>>>2|a<<30)^(a>>>13|a<<19)^(a>>>22|a<<10), maj=(a&b)^(a&c)^(b&c), t2=(s0+maj)>>>0;[j,g,f,e,d,c,b,a]=[g,f,e,(d+t1)>>>0,c,b,a,(t1+t2)>>>0]}h=h.map((x,i)=>(x+[a,b,c,d,e,f,g,j][i])>>>0)}return h.map(x=>x.toString(16).padStart(8,'0')).join('')
}
const sha1=value=>{const input=typeof value==='string'?enc.encode(value):new Uint8Array(value),size=((input.length+9+63)>>6)<<6,data=new Uint8Array(size);data.set(input);data[input.length]=128;const bits=input.length*8;data[size-4]=bits>>>24;data[size-3]=bits>>>16;data[size-2]=bits>>>8;data[size-1]=bits;let h=[0x67452301,0xefcdab89,0x98badcfe,0x10325476,0xc3d2e1f0];for(let offset=0;offset<size;offset+=64){const w=new Uint32Array(80);for(let i=0;i<16;i++)w[i]=new DataView(data.buffer,offset).getUint32(i*4);for(let i=16;i<80;i++)w[i]=((w[i-3]^w[i-8]^w[i-14]^w[i-16])<<1|(w[i-3]^w[i-8]^w[i-14]^w[i-16])>>>31)>>>0;let [a,b,c,d,e]=h;for(let i=0;i<80;i++){let f,k;if(i<20){f=(b&c)|(~b&d);k=0x5a827999}else if(i<40){f=b^c^d;k=0x6ed9eba1}else if(i<60){f=(b&c)|(b&d)|(c&d);k=0x8f1bbcdc}else{f=b^c^d;k=0xca62c1d6}const temp=(((a<<5)|(a>>>27))+f+e+k+w[i])>>>0;e=d;d=c;c=((b<<30)|(b>>>2))>>>0;b=a;a=temp}h=[(h[0]+a)>>>0,(h[1]+b)>>>0,(h[2]+c)>>>0,(h[3]+d)>>>0,(h[4]+e)>>>0]}return h.map(x=>x.toString(16).padStart(8,'0')).join('')}
const serviceHash=algorithm=>{if(algorithm!=='sha256'&&algorithm!=='sha1')throw Error('Unsupported page service digest');const parts=[];const hash={update:part=>{parts.push(typeof part==='string'?enc.encode(part):new Uint8Array(part));return hash},digest:encoding=>{if(encoding!=='hex')throw Error('Unsupported page service digest encoding');return algorithm==='sha1'?sha1(Buffer.concat(parts)):sha256(Buffer.concat(parts))}};return hash}
const serviceHmac=(algorithm,key)=>{if(algorithm!=='sha256')throw Error('Unsupported page service digest');let secret=typeof key==='string'?enc.encode(key):new Uint8Array(key);const fromHex=value=>{const out=new Uint8Array(value.length/2);for(let i=0;i<out.length;i++)out[i]=parseInt(value.slice(i*2,i*2+2),16);return out};if(secret.length>64)secret=fromHex(sha256(secret));const block=new Uint8Array(64);block.set(secret);const innerPad=new Uint8Array(64),outerPad=new Uint8Array(64);for(let i=0;i<64;i++){innerPad[i]=block[i]^0x36;outerPad[i]=block[i]^0x5c}const parts=[];const hash={update:part=>{parts.push(typeof part==='string'?enc.encode(part):new Uint8Array(part));return hash},digest:encoding=>{const message=Buffer.concat(parts),inner=new Uint8Array(64+message.length);inner.set(innerPad);inner.set(message,64);const innerDigest=fromHex(sha256(inner)),outer=new Uint8Array(96);outer.set(outerPad);outer.set(innerDigest,64);const result=sha256(outer);if(encoding==='hex')return result;if(encoding==='base64')return Buffer.from(fromHex(result)).toString('base64');if(encoding==null)return Buffer.from(fromHex(result));throw Error('Unsupported page service digest encoding')}};return hash}

const pageEvents=()=>{const events=new Map();const on=(name,fn,once)=>{if(typeof fn!=='function')throw TypeError('Listener must be a function');const wrapped=once?(...args)=>{remove(name,wrapped);return fn(...args)}:fn;(events.get(name)||events.set(name,[]).get(name)).push(wrapped);return wrapped};const remove=(name,fn)=>{const list=events.get(name)||[];const i=list.lastIndexOf(fn);if(i>=0)list.splice(i,1);if(!list.length)events.delete(name)};return {on(name,fn){on(name,fn,false);return this},once(name,fn){on(name,fn,true);return this},removeListener(name,fn){remove(name,fn);return this},emit(name,...args){for(const fn of [...(events.get(name)||[])])fn(...args);return this}}}
const pageHTTP=Object.freeze({STATUS_CODES:{200:'OK',204:'No Content',400:'Bad Request',401:'Unauthorized',403:'Forbidden',404:'Not Found',405:'Method Not Allowed',413:'Payload Too Large',500:'Internal Server Error',502:'Bad Gateway',503:'Service Unavailable'},createServer(handler){let port=0,closed=false,server;const events=pageEvents();const dispatch=async req=>{const body=new Buffer(await req.arrayBuffer());const nodeReq={method:req.method,url:new URL(req.url).pathname+new URL(req.url).search,headers:Object.fromEntries(req.headers),on(name,fn){if(name==='data'&&body.length)queueMicrotask(()=>fn(Buffer.from(body)));if(name==='end')queueMicrotask(()=>fn());return this},once(name,fn){return this.on(name,fn)},[Symbol.asyncIterator]:async function*(){if(body.length)yield Buffer.from(body)},setEncoding(){return this},destroy(){}};let status=200,headers={},chunks=[],ended=false;let resolveResponse;const done=new Promise(resolve=>{resolveResponse=resolve});const nodeRes={req:nodeReq,get headersSent(){return ended},get statusCode(){return status},set statusCode(value){status=Number(value)},setHeader(name,value){headers[String(name).toLowerCase()]=String(value)},getHeader(name){return headers[String(name).toLowerCase()]},writeHead(code,more){status=Number(code);if(more)for(const [name,value] of Object.entries(more))this.setHeader(name,value);return this},write(value){chunks.push(Buffer.from(value));return true},end(value){if(ended)return this;ended=true;if(value!=null)chunks.push(Buffer.from(value));resolveResponse(new Response(Buffer.concat(chunks),{status,headers}));return this}};try{const result=handler(nodeReq,nodeRes);if(result&&typeof result.then==='function')await result}catch(error){if(!headers['content-type'])headers['content-type']='text/plain; charset=utf-8';status=500;resolveResponse(new Response(String(error?.message||error),{status,headers}))}return done};server={...events,get listening(){return !closed&&port>0},listen(value,host){const requested=typeof value==='object'?Number(value?.port||0):Number(value||0);const hostname=typeof value==='object'?value?.host||'127.0.0.1':host||'127.0.0.1';if(hostname!=='127.0.0.1'&&hostname!=='localhost')throw Object.assign(Error('loopback only'),{code:'EACCES'});port=requested||48000+servers.size;if(servers.has(port)){queueMicrotask(()=>events.emit('error',Object.assign(Error('address in use'),{code:'EADDRINUSE'})));return this}servers.set(port,dispatch);queueMicrotask(()=>events.emit('listening'));return this},address(){return port?{address:'127.0.0.1',family:'IPv4',port}:null},close(callback){if(port)servers.delete(port);closed=true;port=0;if(callback)queueMicrotask(callback);return this}};return server}})
const load=id=>{
 switch(id.replace(/^node:/,'')){
 case 'fs/promises':return fs
 case 'fs':return pageFSNode
 case 'os':return pageOSModule
 case 'path':return path
 case 'url':return pageURLModule
 case 'util':return {stripVTControlCharacters:x=>x}
 case 'buffer':return {Buffer}
 case 'http':return pageHTTP
 case 'crypto':return {createHash:serviceHash,createHmac:serviceHmac,randomBytes:n=>rand(n),randomUUID:()=>crypto.randomUUID(),timingSafeEqual:(a,b)=>a.length===b.length&&a.every((x,i)=>x===b[i])}
 default:throw Error('不支持的页面模块: '+id)
 }
}
class PageCryptoHasher {constructor(algorithm){this.hash=serviceHash(algorithm)}update(value){this.hash.update(value);return this}digest(encoding){return this.hash.digest(encoding)}}
const pageBunFile=p=>{const value=String(p instanceof URL?p.pathname:p),data=packageRead(value),file=new Blob([data],{type:({'.html':'text/html','.js':'text/javascript','.css':'text/css','.svg':'image/svg+xml','.png':'image/png'}[path.extname(value)]||'application/octet-stream')});file.exists=async()=>true;file.bytes=async()=>new Uint8Array(data);file.text=async()=>dec.decode(data);file.json=async()=>JSON.parse(await file.text());return file}
const Bun={sleep:n=>new Promise(r=>setTimeout(r,n)),file:pageBunFile,CryptoHasher:PageCryptoHasher,env:process.env,serve:cfg=>{
 let port=Number(cfg.port??servicePort)
 if(port===0){
  port=48000
  while(port<=65535&&(port===servicePort||servers.has(port)))port++
 }
 if(port>65535||servers.has(port))throw Object.assign(Error('address in use'),{code:'EADDRINUSE'})
 servers.set(port,cfg.fetch)
 return {port,url:new URL('http://127.0.0.1:'+port),stop:()=>{if(servers.get(port)===cfg.fetch)servers.delete(port)}}
}}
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
 return call(servicePort,path+u.search,{...init,headers:Object.fromEntries(new Headers(init.headers))})
}
async function render(){
 const target=new URL('http://127.0.0.1:'+servicePort+'/');target.search=location.search
 const response=await fetch(target,{headers:{'sec-fetch-mode':'navigate'}})
 if(!response.ok)throw Error('页面服务返回 HTTP '+response.status)
 const html=await response.text()
 const fingerprint=html.match(/window[.]__FINGERPRINT__=({[^]*?})<[/]script>/)
 if(options.reference&&!fingerprint)throw Error('Fingerprint 页面缺少服务初始化数据')
 if(fingerprint){
   let config
   try{config=JSON.parse(fingerprint[1])}catch{throw Error('Fingerprint 服务初始化数据无效')}
   if(typeof config.token!=='string'||!config.token)throw Error('Fingerprint 页面未获得服务授权')
   window.__FINGERPRINT__=config
 }
 const safeHTML=fingerprint?html.replace(/<script[^>]*>window[.]__FINGERPRINT__=({[^]*?})<[/]script>/,''):html
 const status=options.reference&&document.querySelector?.('[data-service-status]')
 if(status){
   const ui=new DOMParser().parseFromString(safeHTML,'text/html')
   const root=ui.getElementById('root'),entry=ui.querySelector('script[type="module"][src]')?.getAttribute('src')
   if(!root||!entry)throw Error('Fingerprint 界面入口无效')
   document.documentElement.lang=ui.documentElement.lang
   document.title=ui.title
   document.head.append(...ui.querySelectorAll('meta[name="theme-color"],link[rel="stylesheet"],style'))
   document.body.append(root)
   const observer=new MutationObserver(()=>{
     if(!root.firstElementChild)return
     observer.disconnect()
     status.remove()
   })
   observer.observe(root,{childList:true})
   try{await import(new URL(entry,base).href)}catch{
     observer.disconnect()
     throw Error('Fingerprint 界面加载失败，请刷新页面')
   }
 }else if(typeof document.open==='function'&&typeof document.write==='function'){
   document.open()
   if(options.reference)document.addEventListener('error',event=>{
     if(event.target?.tagName==='SCRIPT')fail(Error('Fingerprint 界面资源加载失败，请重新打开页面'))
   },true)
   document.write(safeHTML)
   document.close()
 }
 else if(document.documentElement&&'innerHTML' in document.documentElement)document.documentElement.innerHTML=safeHTML
 return html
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
