package plugin

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestMobileProviderCallbackAbortSignal(t *testing.T) {
	source := `export default function Plugin() {
  return {
    provider:{id:'fixture',name:'Fixture',models:{}},
    auth:{provider:'fixture',methods:[{type:'oauth',label:'Fixture',async authorize(_, {signal:original}) {
      return {method:'code',url:'https://example.invalid/',async callback(code, {signal}) {
        if (signal === original || signal.aborted) throw Error('unexpected signal')
        signal.throwIfAborted()
        const abort = () => { throw Error('unexpected abort') }
        signal.addEventListener('abort',abort,{once:true})
        try {
          const ctl = new AbortController()
          const combined = AbortSignal.any([original,signal,ctl.signal])
          const request = new Request('https://example.invalid/',{signal})
          if (request.signal.aborted || combined.aborted) throw Error('premature abort')
          ctl.abort()
          if (!combined.aborted || signal.aborted) throw Error('signal scope')
          await require('node:timers/promises').setTimeout(1,undefined,{signal})
          if (code === 'deny') return {type:'failed',error:'access_denied private-detail'}
          if (code === 'throw') throw Error('HTTP 403 private-detail')
          return {type:'success',access:'fixture-access',refresh:'fixture-refresh'}
        } finally {
          signal.removeEventListener('abort',abort)
        }
      }}
    }}]}
  }
}`
	root := mobileProviderFixture(t, source)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = Remove(context.Background(), entry.Spec) }()
	const denied = "登录回调失败：服务端拒绝授权，请确认登录方式与账户权限"
	for _, code := range []string{"deny", "throw", "allow"} {
		var authorization Authorization
		if err := Call(ctx, "authorize", map[string]any{"provider": "fixture", "method": 0, "account": "new"}, &authorization); err != nil {
			t.Fatal(err)
		}
		if authorization.Session == "" {
			t.Fatal("missing OAuth session")
		}
		input := map[string]any{"session": authorization.Session, "code": code}
		var output map[string]any
		err := Call(ctx, "callback", input, &output)
		switch code {
		case "deny":
			if err != nil || output["ok"] != false || output["error"] != denied {
				t.Fatalf("unexpected callback denial, err=%v", err)
			}
		case "throw":
			if err == nil || err.Error() != denied {
				t.Fatal("unexpected callback exception")
			}
		default:
			if err != nil || output["ok"] != true || output["provider"] != "fixture" {
				t.Fatalf("callback failed, err=%v", err)
			}
		}
		if code != "allow" && len(Auths("fixture")) != 0 {
			t.Fatal("failed callback persisted credentials")
		}
		if err := Call(ctx, "callback", input, &output); err == nil {
			t.Fatal("callback session reused")
		}
	}
	if len(Auths("fixture")) != 1 {
		t.Fatal("missing authorized account")
	}
}

func TestMobileProviderCallbackLoopbackSignal(t *testing.T) {
	source := `import http from 'node:http'
export default function Plugin() {
  return {
    provider:{id:'fixture',name:'Fixture',models:{}},
    auth:{provider:'fixture',methods:[{type:'oauth',label:'Fixture',async authorize() {
      let finish
      const done = new Promise(resolve => { finish = resolve })
      const server = http.createServer((req,res) => {
        if (req.url !== '/callback?state=fixture') return res.writeHead(400).end()
        res.writeHead(200).end()
        finish({type:'success',key:'fixture-key'})
      })
      await new Promise((resolve,reject) => {
        server.once('error',reject)
        server.listen(0,'127.0.0.1',resolve)
      })
      return {url:'http://127.0.0.1:'+server.address().port+'/callback',method:'auto',async callback(code,{signal}) {
        if (code !== undefined) throw Error('unexpected code')
        const cancel = () => finish({type:'failed',error:'cancelled'})
        signal.addEventListener('abort',cancel,{once:true})
        try { return await done }
        finally { signal.removeEventListener('abort',cancel) }
      }}
    }}]}
  }
}`
	root := mobileProviderFixture(t, source)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	vm, err := mobileOpen(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := vm.call(ctx, "providerInit", map[string]any{"spec": root}, &ids); err != nil {
		t.Fatal(err)
	}
	var authorization Authorization
	if err := vm.call(ctx, "providerAuthorize", map[string]any{"provider": "fixture"}, &authorization); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 5 * time.Second}
	replies := make(chan [2]int, 1)
	go func() {
		var status [2]int
		for i, state := range []string{"other", "fixture"} {
			res, err := client.Get(authorization.URL + "?state=" + state)
			if err != nil {
				break
			}
			status[i] = res.StatusCode
			_ = res.Body.Close()
		}
		replies <- status
	}()
	var result struct{ Type string }
	err = vm.call(ctx, "providerCallback", map[string]any{"session": authorization.Session, "code": "ignored"}, &result)
	if status := <-replies; err != nil || result.Type != "success" || status != [2]int{400, 200} {
		t.Fatalf("callback type=%s status=%v err=%v", result.Type, status, err)
	}
}

func TestMobileProviderAfterLoginSignal(t *testing.T) {
	source := `export default function Plugin(){
  const validate = s=>{
    if(!s || s.aborted || typeof s.addEventListener !== 'function') throw Error('Missing event API')
    const ctl = new AbortController()
    const joined = AbortSignal.any([s,ctl.signal])
    const request = new Request('https://example.invalid/', {signal:s})
    ctl.abort()
    if(!joined.aborted || s.aborted || request.signal.aborted) throw Error('Invalid signal scope')
  }
  return {provider:{id:'fixture',name:'Fixture',async models(_,o){validate(o.signal);return {test:{id:'test',name:'Test'}}}},auth:{provider:'fixture',methods:[{type:'oauth',label:'Fixture',async authorize(){return {method:'code',url:'https://example.invalid/',async callback(){return {type:'success',key:'fixture',metadata:{label:'demo'}}}}}}],
    async usage(a,b,o){validate(o.signal);return {plan:'plan',actions:[{id:'ok',label:'OK'}]}},
    async calls(a,b,o){validate(o.signal);return {calls:[{rid:'test',t:123}]}},
    async action(a,b,o){validate(o.signal);return {message:'OK'}},
    async loader(getAuth){
      const auth=await getAuth()
      if(auth?.type!=='api'||auth?.metadata?.label!=='demo')throw Error('auth storage')
      return {fetch:async (url,o)=>{validate(o.signal);return new Response('data: hello\n\ndata: [DONE]\n\n',{status:200,headers:{'Content-Type':'text/event-stream'}})}}
    }
  }}
}`
	root := mobileProviderFixture(t, source)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	entry, err := AddExact(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = Remove(context.Background(), entry.Spec) }()
	var authorization Authorization
	if err := Call(ctx, "authorize", map[string]any{"provider": "fixture", "method": 0, "account": "new"}, &authorization); err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := Call(ctx, "callback", map[string]any{"session": authorization.Session, "code": "ok"}, &saved); err != nil || saved["ok"] != true {
		t.Fatal("fixture login failed")
	}
	account, auth := mobileProviderAuth("fixture", "")
	if account == "" || auth == nil {
		t.Fatal("missing stored account")
	}
	vm, err := mobileOpen(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := vm.call(ctx, "providerInit", map[string]any{"spec": root}, &ids); err != nil {
		t.Fatal(err)
	}
	var providers []Provider
	if err := vm.call(ctx, "providerList", map[string]any{"providerAuths": map[string]any{"fixture": auth}, "providerAccounts": map[string]any{"fixture": account}}, &providers); err != nil || len(providers) != 1 || len(providers[0].Models) != 1 || providers[0].Models[0].ID != "test" {
		t.Fatal("missing dynamic model", err)
	}
	input := map[string]any{"provider": "fixture", "auth": auth, "authAccount": account, "account": account, "id": "ok", "fetchRequest": map[string]any{"url": "https://example.invalid/"}}
	var usage struct{ Plan string }
	if err := vm.call(ctx, "providerUsage", input, &usage); err != nil || usage.Plan != "plan" {
		t.Fatal("usage", err)
	}
	var calls struct{ Calls []struct{ RID string } }
	if err := vm.call(ctx, "providerCalls", input, &calls); err != nil || len(calls.Calls) != 1 || calls.Calls[0].RID != "test" {
		t.Fatal("calls", err)
	}
	var action struct{ Message string }
	if err := vm.call(ctx, "providerAction", input, &action); err != nil || action.Message != "OK" {
		t.Fatal("action", err)
	}
	var fetch struct {
		Response struct {
			Status     int
			BodyBase64 []byte
		}
	}
	if err := vm.call(ctx, "providerFetch", input, &fetch); err != nil || fetch.Response.Status != 200 || string(fetch.Response.BodyBase64) != "data: hello\n\ndata: [DONE]\n\n" {
		t.Fatal("fetch", err)
	}
}
