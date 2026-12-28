package gui

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMobileMarketPageFingerprintDetection(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, home)
	}
	root := mobilePageArchive(t, "MAGPIE_TEST_FINGERPRINT_10_TGZ", "a0e5ab2e75b6505b31f5d4ed964077e0b286b106cf1e18261afb665969383f34")
	const detector = `{"schema":"shared-detector-v2","bank_built_at":"2026-01-01T00:00:00Z","model_ids":["fixture"],"response_counts":[3]}`
	bank := append(binary.LittleEndian.AppendUint32(nil, uint32(len(detector))), detector...)
	const chunk = "shared_detector.bin.0123456789abcdef.0.zst"
	frame := append([]byte{0x28, 0xb5, 0x2f, 0xfd, 0x20, byte(len(bank)), byte(len(bank)<<3 | 1), byte(len(bank) >> 5), 0}, bank...)
	manifest := fmt.Sprintf(`{"schema":"lmfpd-data-v1","detector_schema":"shared-detector-v2","built_at":"2026-01-01T00:00:00Z","models":[{"id":"fixture","response_count":3}],"files":{"shared_detector.bin":{"sha256":"%x","bytes":%d,"parts":[%q]}}}`, sha256.Sum256(bank), len(frame), chunk)
	count := regexp.MustCompile(`\b(29[2-9]|3[0-2][0-9]|33[0-2])\b`)
	var calls atomic.Int32
	var offline atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("page credentials leaked")
		}
		if offline.Load() && strings.HasPrefix(r.URL.Path, "/bank/") {
			http.Error(w, "offline", 503)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /bank/bundle.json":
			io.WriteString(w, manifest)
		case "GET /bank/chunks/" + chunk:
			w.Write(frame)
		case "GET /v1/models":
			io.WriteString(w, `{"data":[{"id":"fixture/text"},{"id":"fixture/slow"},{"id":"fixture/error"}]}`)
		case "GET /v1/magpie/quotas":
			io.WriteString(w, `{"data":[{"provider":"fixture","user":"test-account"}]}`)
		case "GET /v1/magpie/route":
			io.WriteString(w, `{}`)
		case "POST /v1/chat/completions":
			var request struct {
				Model    string
				Messages []struct{ Content string }
			}
			if json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Messages) == 0 || r.Header.Get("X-Magpie-Account") != "test-account" || r.Header.Get("X-Magpie-Session") == "" {
				t.Error("invalid sample request")
				http.Error(w, "bad sample", 400)
				return
			}
			switch request.Model {
			case "fixture/slow":
				select {
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
					t.Error("model request not cancelled")
				}
			case "fixture/error":
				http.Error(w, "unavailable", 503)
			case "fixture/text":
				calls.Add(1)
				n, err := strconv.Atoi(count.FindString(request.Messages[len(request.Messages)-1].Content))
				if err != nil {
					t.Error("missing requested sample size")
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("X-Magpie-Model", request.Model)
				fmt.Fprintf(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":%q}}]}\n\ndata: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", strings.Repeat("7, ", n-1)+"7")
			default:
				t.Error("unexpected model")
			}
		default:
			t.Error("unexpected upstream route")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("MAGPIE_ADDR", strings.TrimPrefix(server.URL, "http://"))
	old := referenceSources
	referenceSources = map[string]string{"primary": server.URL + "/bank/", "mirror": server.URL + "/bank/"}
	defer func() { referenceSources = old }()
	referenceCatalog.Lock()
	previous := referenceCatalog.sources
	referenceCatalog.sources = map[string]referenceRelease{}
	referenceCatalog.Unlock()
	defer func() { referenceCatalog.Lock(); referenceCatalog.sources = previous; referenceCatalog.Unlock() }()
	const api = `
const request=(path,method='GET',body)=>window.fetch('api/'+path,{method,headers:{Authorization:'Bearer '+window.__FINGERPRINT__.token,'Content-Type':'application/json'},body:body&&JSON.stringify(body)})
const read=async(path,method,body,status=200)=>{
 const response=await request(path,method,body)
 assert.equal(response.status,status,path+' '+response.status)
 return response.json()
}
`
	h, base := mobileRunPage(t, root, api+`
assert.equal((await window.fetch('api/jobs',{method:'POST'})).status,401)
const initial=await read('bootstrap')
assert.equal(initial.demo,false)
assert.equal(initial.accounts[0].id,'test-account')
assert.equal((await read('bank/check?force=1','POST')).bank.modelCount,1)
const run=async(name,expected)=>{
 const job=await read('jobs','POST',{targets:[{model:'fixture/'+name,account:'test-account'}],api:'chat_completions',strict:true,effort:'default',serviceTier:'default',targetParallel:1,sampleParallel:1,deadlineSeconds:15},202)
 const path='jobs/'+job.id
 const stream=await request(path+'/events')
 assert.equal(stream.status,200)
 assert.match(stream.headers.get('content-type'),/text\/event-stream/)
 const reader=stream.body.getReader()
 let state,cancelled=false
 for(;;){
  const {value,done}=await reader.read()
  if(done)break
  const data=new TextDecoder().decode(value).split('\n').find(line=>line.startsWith('data: '))
  if(!data)continue
  state=JSON.parse(data.slice(6))
  if(name==='slow'&&!cancelled&&state.state==='running'){
   cancelled=true
   assert.equal((await request(path+'/cancel')).status,405)
   await read(path+'/cancel','POST')
  }
 }
 const result=state.results[0]
 assert.equal(state.state,expected,name+' '+state.state+' '+(result.samples[0].error||''))
 if(name==='text'){
  assert.equal(result.analysis.used_outputs,3)
  assert.equal(result.samples.length,3)
  assert.ok(result.samples.every(s=>s.state==='complete'&&s.expected_count===s.count))
 }else if(name==='error')assert.match(result.samples[0].error,/HTTP 503/)
 else assert.equal(cancelled,true)
 while(JSON.parse(await fs.readFile('/data/jobs/'+job.id+'.json','utf8')).state!==expected)await Bun.sleep(10)
 return job.id
}
const first=await run('text','completed')
await run('slow','cancelled')
assert.notEqual(await run('text','completed'),first)
await run('error','failed')
`)
	if n := calls.Load(); n != 6 {
		t.Fatalf("expected six successful model requests, got %d", n)
	}
	probe := func(method, path, origin string, status int) http.Header {
		t.Helper()
		r := httptest.NewRequest(method, "http://127.0.0.1:12345"+base+"_gateway/v1/"+path, nil)
		r.RemoteAddr = "127.0.0.1:50000"
		r.Header.Set("Origin", origin)
		if method == "OPTIONS" {
			r.Header.Set("Access-Control-Request-Method", "POST")
			r.Header.Set("Access-Control-Request-Headers", "content-type,x-magpie-page,x-magpie-session,x-magpie-account")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Location") != "" {
			t.Fatalf("%s %s returned %d (Allow %q)", method, path, w.Code, w.Header().Get("Allow"))
		}
		return w.Header()
	}
	headers := probe("OPTIONS", "chat/completions", "null", 204)
	if headers.Get("Access-Control-Allow-Methods") != "POST" || !strings.Contains(headers.Get("Access-Control-Allow-Headers"), "X-Magpie-Page") {
		t.Fatal("missing page gateway preflight permissions")
	}
	probe("POST", "chat/completions", "null", 403)
	probe("POST", "models", "null", 405)
	probe("GET", "models", "https://example.invalid", 403)
	offline.Store(true)
	mobileRunPage(t, root, api+`
const fresh=await read('bootstrap')
assert.equal(fresh.bankStatus.state,'cached')
assert.deepEqual(fresh.jobs.map(j=>j.state).sort(),['cancelled','completed','completed','failed'])
const saved=await read('jobs/'+fresh.jobs.find(j=>j.state==='completed').id)
assert.equal(saved.results[0].analysis.used_outputs,3)
assert.equal((await read('bank/check','POST')).bank.modelCount,1)
assert.equal((await read('bank/check?force=1','POST')).bankUpdate.state,'failed')
`)
}
