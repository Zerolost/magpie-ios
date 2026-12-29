package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

const mobileHostedAuthorizationSource = `import { createServer } from 'node:http'
import { createHash, randomBytes } from 'node:crypto'
let page, count = 0
export async function Service(ctx, opts) {
  page = () => {
    if (count) return
    const service = createServer((req,res) => res.end(String(++count)))
    service.listen(opts.port,'127.0.0.1')
    count++
  }
  if (opts.eager) page()
  return {}
}
export function SignIn({magpie}) {
  return {provider:{id:'combined',name:'Combined',models:{}},auth:{provider:'combined',methods:[
    {type:'oauth',label:'Browser',async authorize(inputs,{signal}) {
      if (signal.aborted || inputs !== undefined || magpie.account('combined') !== 'combined') throw Error('wrong context')
      page()
      const state = randomBytes(16).toString('hex')
      const challenge = createHash('sha256').update(randomBytes(32).toString('base64url')).digest('base64url')
      let finish
      const done = new Promise(resolve => { finish = resolve })
      const callback = createServer((req,res) => {
        if (new URL(req.url,'http://localhost').searchParams.get('state') !== state) return res.writeHead(400).end()
        res.writeHead(200).end()
        finish({type:'success',key:'test-only'})
      })
      await new Promise((resolve,reject) => {
        callback.once('error',reject)
        callback.once('listening',resolve)
        callback.listen(0,'127.0.0.1')
      })
      const url = new URL('https://example.invalid/authorize')
      url.searchParams.set('redirect_uri','http://localhost:'+callback.address().port+'/return')
      url.searchParams.set('state',state)
      url.searchParams.set('code_challenge',challenge)
      return {url:url.toString(),method:'auto',async callback(code,{signal}) {
        if (code !== undefined || signal.aborted) throw Error('wrong callback')
        return done
      }}
    }},
    {type:'oauth',label:'File',async authorize() {
      page()
      return {type:'failed',error:'System file picker unavailable: private-input'}
    }}
  ]}}
}`

func TestMobileProviderHostedAuthorization(t *testing.T) {
	for _, mode := range []string{"eager", "late-denial", "late-cancel"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
			t.Setenv("MAGPIE_PLUGIN_MARKET", "off")
			manifest := []byte(`{"name":"combined-local","version":"1.0.0","keywords":["opencode-plugin"],"main":"./main.mjs","magpie":{"name":"Combined","page":{"title":"Local","file":"gui/start.html","service":{"port":37234,"option":"port"}}}}`)
			files := map[string][]byte{"package.json": manifest, "gui/start.html": []byte(`<title>Local</title>`), "main.mjs": []byte(mobileHostedAuthorizationSource)}
			meta := iosNPMManifestMap(manifest)
			pkg := IOSPackageBundle{Name: "combined-local", Version: "1.0.0", Manifest: meta, ManifestData: manifest, Entry: iosNPMModuleEntry(meta, files), Files: files}
			root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+IOSNPMBundleDigest(pkg))
			if err := os.MkdirAll(root, 0700); err != nil {
				t.Fatal(err)
			}
			if err := BuildIOSPluginBundle(root, pkg, "magpie.generated.cjs"); err != nil {
				t.Fatal(err)
			}
			list, err := json.Marshal(List{Plugins: []Entry{{Spec: root, Options: map[string]any{"port": 37235, "eager": mode == "eager"}}}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(ListPath(), list, 0600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { IOSPackageRuntimeChanged(root) })
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			checkPage := func(want string) {
				t.Helper()
				res, body, err := IOSModuleRequest(ctx, root, root, 37235, map[string]any{"url": "/", "method": "GET"})
				if err != nil || res.Status != 200 || string(body) != want {
					t.Fatal("page unavailable or recreated")
				}
			}
			if mode == "late-cancel" {
				first, err := Authorize(ctx, "combined", 0, nil, NewAccount)
				if err != nil || first.Session == "" {
					t.Fatal("browser authorization did not start")
				}
				CancelAuthorization(first.Session)
			} else {
				_, err := Authorize(ctx, "combined", 1, nil, NewAccount)
				if !errors.Is(err, ErrFailed) || !strings.Contains(err.Error(), "文件选择器") || strings.Contains(err.Error(), "private-input") {
					t.Error("file authorization did not return a safe alternative")
				}
			}
			checkPage("2")
			if len(Auths("combined")) != 0 {
				t.Fatal("credentials persisted before callback")
			}
			auth, err := Authorize(ctx, "combined", 0, nil, NewAccount)
			if err != nil || auth.Session == "" || auth.Method != "auto" {
				t.Fatal("browser authorization did not start")
			}
			defer CancelAuthorization(auth.Session)
			u, err := url.Parse(auth.URL)
			if err != nil || u.Host != "example.invalid" || len(u.Query().Get("state")) != 32 || len(u.Query().Get("code_challenge")) != 43 {
				t.Fatal("invalid authorization parameters")
			}
			redirect, err := url.Parse(u.Query().Get("redirect_uri"))
			if err != nil || redirect.Scheme != "http" || redirect.Hostname() != "localhost" || redirect.Port() == "" || redirect.Path != "/return" {
				t.Fatal("invalid loopback redirect")
			}
			checkPage("3")
			client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			replies := make(chan [2]int, 1)
			go func() {
				var codes [2]int
				for i, state := range []string{"wrong", u.Query().Get("state")} {
					req, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+redirect.Port()+"/return?state="+url.QueryEscape(state), nil)
					if err != nil {
						break
					}
					req.Host = redirect.Host
					res, err := client.Do(req)
					if err != nil {
						break
					}
					codes[i] = res.StatusCode
					_ = res.Body.Close()
				}
				replies <- codes
			}()
			saved, err := Finish(ctx, auth.Session, "")
			if codes := <-replies; err != nil || saved.Account != "combined" || codes != [2]int{400, 200} || len(Auths("combined")) != 1 {
				t.Fatalf("loopback authorization failed, status=%v", codes)
			}
			if _, err := Finish(ctx, auth.Session, ""); err == nil {
				t.Fatal("replayed session")
			}
			checkPage("4")
		})
	}
}

func TestMobileProviderAuthorizeDynamicAnswers(t *testing.T) {
	ctx := mobileAccountFixture(t, `export default () => ({auth:{provider:'dynamic',methods:[
    {type:'oauth',label:'Dynamic',ask(values){return values.region ? null : {type:'text',key:'region',message:'Region'}},
      async authorize(values,{signal}) {
        if (values?.region !== 'local' || signal.aborted) return {type:'failed',error:'missing input'}
        return {url:'https://example.invalid/',method:'code',callback(){return {type:'failed'}}}
      }},
    {type:'oauth',label:'Busy',authorize(){return {type:'failed',error:'EADDRINUSE private-input'}}},
    {type:'oauth',label:'Invalid',authorize(){return {url:'https://example.invalid/'}}},
    {type:'oauth',label:'Unknown',authorize(){return {type:'failed',error:'private-input'}}}
  ]}})`)
	var prompt struct{ Prompt *struct{ Key string } }
	if err := Call(ctx, "prompt", map[string]any{"provider": "dynamic", "method": 0}, &prompt); err != nil || prompt.Prompt == nil || prompt.Prompt.Key != "region" {
		t.Fatal("missing dynamic prompt")
	}
	auth, err := Authorize(ctx, "dynamic", 0, map[string]string{"region": "local"}, NewAccount)
	if err != nil || auth.Session == "" {
		t.Fatal("dynamic answers lost")
	}
	CancelAuthorization(auth.Session)
	for i, want := range []string{"回调端口", "未提供授权回调", "插件未完成授权"} {
		_, err := Authorize(ctx, "dynamic", i+1, nil, NewAccount)
		if !errors.Is(err, ErrFailed) || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "private-input") {
			t.Fatalf("unsafe or incorrect authorization failure for method %d", i+1)
		}
	}
}
