package plugin

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMobileProviderHTTPModules(t *testing.T) {
	r := mobileTraceFixture(t, `async () => ({fetch:async (url,init) => {
    const https = require('node:https')
    const http = require('node:http')
    if (https!==require('https') || http!==require('http')) throw Error('aliases')
    let wrong = false
    try { https.request('http://example.invalid') } catch (e) { wrong = e.code==='ERR_INVALID_PROTOCOL' }
    if (!wrong) throw Error('wrong scheme accepted')
    const aborted = await new Promise(resolve=>{
      const req=https.get(url,()=>resolve(false))
      req.on('error',()=>resolve(false)).once('abort',()=>resolve(true))
      req.abort()
    })
    if (!aborted) throw Error('not aborted')
    const chunks = await new Promise((resolve,reject) => {
      const req=https.request(new URL(url),{method:'POST',headers:{'X-Test':'initial'}},async res=>{
        try {
          if (res.statusCode!==307 || res.headers['set-cookie'].length!==2 || res.rawHeaders.filter(x=>x==='Set-Cookie').length!==2) throw Error('headers')
          const list=[]
          for await (const chunk of res) list.push(chunk)
          resolve(Buffer.concat(list))
        } catch(e){ reject(e) }
      })
      req.on('error',reject)
      req.setHeader('X-Test','updated')
      req.write(Buffer.from([0,255]))
      req.end('A')
    })
    const next = await new Promise((resolve,reject)=>{
      http.get({hostname:'fixture.invalid',port:9001,path:'/path?q=2'},res=>{
        let text=''
        res.setEncoding('utf8')
        res.on('data',v=>{text+=v}).once('end',()=>resolve(text)).on('error',reject)
      }).on('error',reject)
    })
    return new Response(chunks.toString('hex')+':'+next)
  }})`)
	old := mobileProviderClient
	defer func() { mobileProviderClient = old }()
	calls := 0
	mobileProviderClient = &http.Client{Transport: mobileTraceRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		h := make(http.Header)
		var status int
		var reply string
		switch calls {
		case 1:
			data, err := io.ReadAll(req.Body)
			if err != nil || string(data) != "\x00\xffA" || req.URL.Scheme != "https" || req.Header.Get("X-Test") != "updated" || req.Method != "POST" {
				return nil, errors.New("bad post")
			}
			h.Add("Set-Cookie", "a=1")
			h.Add("Set-Cookie", "b=2")
			h.Set("Location", "https://other.invalid/")
			status, reply = 307, "\x80\x00"
		case 2:
			if req.URL.String() != "http://fixture.invalid:9001/path?q=2" || req.Method != "GET" {
				return nil, errors.New("bad get")
			}
			status, reply = 200, "响应"
		default:
			return nil, errors.New("unexpected request")
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(reply)), Request: req}, nil
	})}
	res, err := Fetch(context.Background(), r)
	if err != nil {
		t.Fatalf("transport calls=%d: %v", calls, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || calls != 2 || string(data) != "8000:响应" {
		t.Fatalf("bad response: %d %q %v", calls, data, err)
	}
}

func TestMobileProviderHTTP2AndDNS(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		data, err := io.ReadAll(req.Body)
		if err != nil || req.ProtoMajor != 2 || req.Method != "POST" || req.URL.Path != "/test" || string(data) != "ping" {
			w.WriteHeader(400)
			return
		}
		w.Header().Set("X-Checked", "yes")
		w.WriteHeader(201)
		_, _ = w.Write([]byte("pong"))
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	old := mobileH2Client
	mobileH2Client = server.Client
	defer func() { mobileH2Client = old }()
	r := mobileTraceFixture(t, `async()=>({fetch:async()=>{
    const dns=require('node:dns')
    if(dns.promises!==require('dns/promises'))throw Error('DNS alias')
    const v4=await new Promise((resolve,reject)=>dns.lookup('localhost',{family:4},(err,ip,family)=>err?reject(err):resolve([ip,family])))
    const list=await dns.promises.lookup('localhost',{all:true,order:'ipv6first'})
    if(v4[0]!=='127.0.0.1'||v4[1]!==4||list[0].address!=='::1'||list[0].family!==6)throw Error('address')
    const h2=require('node:http2')
    const session=h2.connect('`+server.URL+`')
    const reply=await new Promise((resolve,reject)=>{
      let value=''
      const req=session.request({':method':'POST',':path':'/test'})
      req.on('error',reject).on('response',h=>{if(h[':status']!==201||h['x-checked']!=='yes')reject(Error('status'))})
      req.on('data',b=>{value+=b.toString()}).on('end',()=>resolve(value))
      req.end('ping')
    })
    session.close()
    return new Response(reply)
  }})`)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	res, err := Fetch(ctx, r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || string(body) != "pong" {
		t.Fatalf("missing echo bytes: %d %v", len(body), err)
	}
}

func TestIOSNPMNodeTLSClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	vm, err := mobileLoadScoped(ctx, `module.exports.onRequest = async () => {
  const tls = require('node:tls'), net = require('node:net')
  if (tls !== require('tls') || typeof tls.TLSSocket !== 'function') return false
  const server = net.createServer(peer => peer.once('data', data => {
    if (data[0] !== 22 || data.toString('hex').includes(Buffer.from('private payload').toString('hex'))) throw Error('not ClientHello')
    peer.end('not a TLS server')
  }))
  server.listen(0, '127.0.0.1')
  const port = server.address().port
  for (const bad of [{rejectUnauthorized:false}, {ca:[]}, {checkServerIdentity() {}}, {host:'example.com'}, {minVersion:'TLSv1'}]) {
    let rejected = false
    try { tls.connect({host:'localhost',port,...bad}) } catch (e) { rejected = e.code === 'ENOTSUP' }
    if (!rejected) return false
  }
  for (const wrap of [false, true]) {
    const opts = {servername:'example.com', rejectUnauthorized:true, ALPNProtocols:['http/1.1']}
    let secure = false, error = ''
    const callback = () => { secure = true }
    const client = wrap ? tls.connect({...opts, socket:net.connect(port,'localhost')},callback) : tls.connect(port,'localhost',opts,callback)
    if (!(client instanceof net.Socket) || !(client instanceof tls.TLSSocket) || client.authorized || !client.encrypted) return false
    const closed = new Promise(resolve => client.once('close',resolve))
    client.once('error', e => { error = e.code })
    client.write('private payload')
    if (!await closed || secure || client.authorized || !client.destroyed || error !== 'EPROTO') return false
  }
  server.close()
  return true
}`, "fixture.tools.js", "")
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Body bool }
	if err := vm.call(ctx, "onRequest", map[string]any{}, &out); err != nil || !out.Body || vm.sockets != nil {
		t.Fatalf("TLS client boundary: %+v, %v", out, err)
	}
}

func TestIOSNode22ReadlineDifferential(t *testing.T) {
	const probe = `
  const {Readable}=require('stream')
  const rl=require('node:readline')
  const bytes=Buffer.from('行一\r\n\n☕\r单行\nlast')
  const result=[]
  for(const r of [rl,require('node:readline/promises')]){
    const input=Readable.from(Array.from(bytes,v=>Buffer.from([v])),{objectMode:false})
    const lines=r.createInterface({input,terminal:false,crlfDelay:Infinity})
    const rows=[]
    for await(const line of lines)rows.push(line)
    result.push(rows)
  }
  result.push(require('node:tty').isatty(-1),rl.promises===require('readline/promises'))
  return JSON.stringify(result)`
	want := iosNode22(t, t.TempDir(), "-e", `(async()=>{`+probe+`})().then(x=>process.stdout.write(x))`)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	vm, err := mobileLoad(ctx, `module.exports.onRequest=async()=>{`+probe+`}`, "")
	if err != nil {
		t.Fatal(err)
	}
	var out struct{ Body string }
	if err := vm.call(ctx, "onRequest", map[string]any{}, &out); err != nil || out.Body != want {
		t.Fatalf("Node %s got %s err %v", want, out.Body, err)
	}
}
