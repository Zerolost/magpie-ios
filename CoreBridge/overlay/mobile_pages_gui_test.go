package gui

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
)

func TestMobileMarketPageLifecycle(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("MAGPIE_IOS_GATEWAY", "1")
	t.Setenv("MAGPIE_PLUGIN_MARKET", "off")
	t.Setenv("MAGPIE_BUN", filepath.Join(home, "missing"))
	if _, err := plugin.LoadNow(); err != nil {
		t.Fatal(err)
	}
	const name = "@fixture/mobile-page"
	const spec = name + "@latest"
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+strings.Repeat("d", 64))
	data := []byte(`{"name":"@fixture/mobile-page","version":"1.0.0","magpie":{"page":{"title":"Fixture","file":"page/index.html","icon":"page/logo.svg"},"panels":[{"slot":"usage","file":"page/index.html"}],"actions":[{"id":"check","menu":"provider"}],"permissions":["usage:summary"]}}`)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"package.json": data, "page/index.html": []byte(`<script src="_magpie/bridge.js"></script>`), "page/logo.svg": []byte(`<svg/>`), "bundle.js": []byte(`throw Error("not a provider")`)}
	plugin.SetIOSNPMInstaller(func(ctx context.Context, s string) (string, string, error) {
		if err := os.MkdirAll(root, 0700); err != nil {
			return "", "", err
		}
		return root, "", plugin.BuildIOSPluginBundle(root, plugin.IOSPackageBundle{Name: name, Version: "1.0.0", Manifest: m, ManifestData: data, Files: files, Entry: "page/index.html"}, "magpie.generated.cjs")
	})
	t.Cleanup(func() { plugin.SetIOSNPMInstaller(nil); plugin.Settle() })
	mux := http.NewServeMux()
	pluginRoutes(mux, nil)
	pluginPageRoutes(mux, true)
	request := func(url, body string, status int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "http://127.0.0.1:12345"+url, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:12345"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s: %d %s", url, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	request("/api/plugins/add", `{"spec":"`+name+`"}`, 200)
	var pages []pluginPage
	if err := json.Unmarshal([]byte(request("/api/plugin-pages", "", 200)), &pages); err != nil || len(pages) != 1 || pages[0].Spec != spec || len(pages[0].Actions) != 1 || plugin.HasMobileBundle() {
		t.Fatalf("page registration failed: %+v %v", pages, err)
	}
	p := pages[0]
	var snapshot struct {
		Version    int
		Pages      []pluginPage
		Panels     []pluginPanel
		Incomplete bool
	}
	fetch := func() {
		t.Helper()
		data := request("/api/plugin-pages?catalog=1", "", 200)
		if err := json.Unmarshal([]byte(data), &snapshot); err != nil || snapshot.Version != 1 || snapshot.Incomplete || snapshot.Pages == nil || snapshot.Panels == nil {
			t.Fatal("invalid combined catalog")
		}
	}
	fetch()
	if len(snapshot.Pages) != 1 || len(snapshot.Panels) != 1 || snapshot.Pages[0].URL != p.URL || snapshot.Panels[0].Spec != p.Spec {
		t.Fatal("catalog mismatch")
	}
	if err := plugin.SetOff(name, true); err != nil {
		t.Fatal(err)
	}
	fetch()
	if len(snapshot.Pages) != 0 || len(snapshot.Panels) != 0 {
		t.Fatal("disabled plugin advertised")
	}
	request(p.URL, "", 404)
	if err := plugin.SetOff(name, false); err != nil {
		t.Fatal(err)
	}
	state, err := os.ReadFile(plugin.ListPath())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(plugin.ListPath(), []byte(`{"plugins":`), 0600); err != nil {
		t.Fatal(err)
	}
	request("/api/plugin-pages?catalog=1", "", 503)
	request(p.URL, "", 404)
	if err = os.WriteFile(plugin.ListPath(), state, 0600); err != nil {
		t.Fatal(err)
	}
	fetch()
	if len(snapshot.Pages) != 1 || len(snapshot.Panels) != 1 {
		t.Fatal("catalog not recovered")
	}
	request(p.URL, "", 200)
	request(p.Icon, "", 200)
	request(strings.TrimSuffix(p.URL, "index.html")+pluginBridgePath, "", 200)
	if !strings.Contains(request("/api/plugin-panels", "", 200), "usage") {
		t.Fatal("panel missing")
	}
	request("/api/plugin-pages/read", `{"spec":"`+spec+`","read":"providers:list"}`, 403)
	request("/api/plugin-pages/options", `{"spec":"`+spec+`","options":{"theme":"dark"}}`, 200)
	if plugin.Load().Plugins[0].Options["theme"] != "dark" {
		t.Fatal("option not saved")
	}
	request("/api/plugins/remove", `{"spec":"`+spec+`"}`, 200)
	request(p.URL, "", 404)
	if _, ok := plugin.IOSPackageTarget(spec); ok {
		t.Fatal("mapping survived removal")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("bundle survived removal")
	}
}

func mobilePageFixture(t *testing.T, source string) (http.Handler, string) {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, home)
	}
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+strings.Repeat("a", 64))
	manifest := []byte(`{"name":"fixture-ui","version":"1.0.0","main":"dist/service.js","magpie":{"page":{"file":"page/index.html","service":{"port":3555,"option":"uiPort"}},"actions":[{"id":"inspect","menu":"provider"}]}}`)
	var m map[string]json.RawMessage
	if err := json.Unmarshal(manifest, &m); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"package.json": manifest, "dist/service.js": []byte(source),
		"page/index.html":    []byte(`<script src="_magpie/bridge.js"></script>`),
		"dist/ui/index.html": []byte(`<!doctype html><html><head><script src="./app.js"></script></head></html>`),
		"dist/ui/app.js":     []byte(`window.appLoaded=true`),
	}
	b := plugin.IOSPackageBundle{Name: "fixture-ui", Version: "1.0.0", Manifest: m, ManifestData: manifest, Files: files, Entry: "page/index.html"}
	if err := plugin.BuildIOSPluginBundle(root, b, "mobile.cjs"); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(plugin.List{Plugins: []plugin.Entry{{Spec: root, Options: map[string]any{"uiPort": 4567}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(settings.Dir(), "plugins.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.LoadNow(); err != nil {
		t.Fatal(err)
	}
	h := serviceMux(true)
	p := listed(t, h)
	if p.Service != pageServicePath || len(p.Actions) != 1 || p.Actions[0].ID != "inspect" {
		t.Fatal("missing page service or action")
	}
	return h, strings.TrimSuffix(p.URL, "index.html") + p.Service
}

func mobilePageResponse(t *testing.T, h http.Handler, path, origin string, status int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest("GET", "http://127.0.0.1:12345"+path, nil)
	r.RemoteAddr = "127.0.0.1:50000"
	r.Header.Set("Origin", origin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s: got %d, want %d", path, w.Code, status)
	}
	return w
}

func TestMobileMarketPageServiceUI(t *testing.T) {
	h, base := mobilePageFixture(t, `export default function() {}`)
	for _, path := range []string{"", "index.html", "ui?lang=zh"} {
		w := mobilePageResponse(t, h, base+path, "", 200)
		if !strings.Contains(w.Body.String(), `<script src="./_runtime.js"></script><script src="./app.js">`) || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox allow-scripts;") {
			t.Fatal("missing early runtime or sandbox")
		}
	}
	mobilePageResponse(t, h, base+"app.js", "null", 200)
	mobilePageResponse(t, h, base+"_gateway/v1/models", "null", 404)
	mobilePageResponse(t, h, base+"_runtime.js", "https://example.invalid", 403)
	mobilePageResponse(t, h, "/api/plugin-pages", "null", 403)
}

func TestMobileMarketPageRequestDispatch(t *testing.T) {
	const service = `function serve(ctx, options) {
  Bun.serve({port: options.port, async fetch(req) {
    const u = new URL(req.url)
    if (u.pathname === '/api/crypto') {
      const crypto = require('crypto')
      const hash = crypto.createHash('sha256').update('abc').digest('hex')
      const hmac = crypto.createHmac('sha256', 'key').update('The quick brown fox jumps over the lazy dog').digest('hex')
      return new Response(hash+'|'+hmac)
    }
    if (u.pathname === '/api/nested') return fetch(new Request(u.origin+'/api/echo?n=2', {method:'POST',body:'inner'}))
    return new Response([u.port,u.pathname,u.search,req.method,req.headers.get('X-Note'),await req.text()].join('|'))
  }})
}`
	for name, entry := range map[string]string{
		"sync":  `export default serve`,
		"named": `export {serve as FixtureUI}`,
		"async": `export default {async server(ctx, options){await Promise.resolve();serve(ctx, options)}}`,
	} {
		t.Run(name, func(t *testing.T) {
			h, base := mobilePageFixture(t, service+"\n"+entry)
			runtime := mobilePageResponse(t, h, base+"_runtime.js", "null", 200).Body.String()
			const setup = `
const assert = require('node:assert/strict')
const crypto = require('node:crypto').webcrypto
const location = new URL('http://127.0.0.1:12345/page/_magpie/service/ui?lang=zh')
const window = {fetch:async input=>new Response('asset:'+input)}
const document = {createElement:()=>({}), documentElement:{append:el=>assert.fail(el.textContent)}}
;`
			const checks = `
;(async()=>{
 const req=new Request(new URL('api/echo?n=1',location), {method:'POST',headers:{'X-Note':'a'},body:'hello'})
 assert.equal(await (await window.fetch(req)).text(),'4567|/api/echo|?n=1|POST|a|hello')
 assert.equal(await (await window.fetch('/api/nested')).text(),'4567|/api/echo|?n=2|POST||inner')
 assert.equal(await (await window.fetch('/api/crypto')).text(),'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad|f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8')
 assert.equal(await (await window.fetch('app.js')).text(),'asset:app.js')
 assert.equal(await (await window.fetch('https://example.invalid/api/echo')).text(),'asset:https://example.invalid/api/echo')
 console.log('done')
})().catch(e=>{console.error(e);process.exitCode=1})`
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "node", "--input-type=commonjs", "-")
			cmd.Stdin = strings.NewReader(setup + runtime + checks)
			if output, err := cmd.CombinedOutput(); err != nil || strings.TrimSpace(string(output)) != "done" {
				t.Fatalf("page dispatch: %v %s", err, output)
			}
		})
	}
}

func mobileFingerprintBundle(t *testing.T) string {
	t.Helper()
	return mobilePageArchive(t, "MAGPIE_TEST_FINGERPRINT_ORIGINAL_TGZ", "57e9f2dd725494e59f71d28edebbeb43315fbcf10c6283c28979fa4b54b7bdc9")
}

func mobilePageArchive(t *testing.T, variable, digest string) string {
	t.Helper()
	archive := os.Getenv(variable)
	if archive == "" {
		t.Skip(variable + " is not configured")
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		t.Fatal("unexpected page archive")
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	files := map[string][]byte{}
	tr := tar.NewReader(gz)
	for {
		h, nextErr := tr.Next()
		if nextErr == io.EOF {
			break
		}
		if nextErr != nil {
			t.Fatal(nextErr)
		}
		name := strings.TrimPrefix(h.Name, "package/")
		if name == h.Name || h.Typeflag != tar.TypeReg {
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(tr, h.Size+1))
		if readErr != nil || int64(len(body)) != h.Size {
			t.Fatalf("archive entry %s: %v", name, readErr)
		}
		files[name] = body
	}
	manifestData := files["package.json"]
	var manifest map[string]json.RawMessage
	var identity struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	}
	if json.Unmarshal(manifestData, &manifest) != nil || json.Unmarshal(manifestData, &identity) != nil || identity.Name == "" || identity.Version == "" {
		t.Fatal("invalid Fingerprint package identity")
	}
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+strings.Repeat("e", 64))
	if err := plugin.BuildIOSPluginBundle(root, plugin.IOSPackageBundle{Name: identity.Name, Version: identity.Version, Manifest: manifest, ManifestData: manifestData, Files: files, Entry: "page/index.html"}, "magpie.generated.cjs"); err != nil {
		t.Fatal(err)
	}
	if plugin.IOSFingerprintVerified(root) != strings.Contains(identity.Name, "fingerprint") {
		t.Fatal("unexpected page trust")
	}
	return root
}

func TestMobileMarketPageFingerprintGatewayHTTP(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, home)
	}
	root := mobileFingerprintBundle(t)
	var calls int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/v1/models", "/v1/magpie/quotas":
			if r.URL.RawQuery == "invalid=1" {
				io.WriteString(w, `{"error":"catalog unavailable"}`)
				return
			}
			if r.URL.RawQuery != "kept=1" {
				http.Error(w, "query missing", 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"data":[]}`)
		case "/v1/responses":
			body, _ := io.ReadAll(r.Body)
			if r.URL.RawQuery != "probe=1" || string(body) != `{"model":"fixture/text"}` || r.Header.Get("X-Magpie-Session") != "session-fixture" || r.Header.Get("Content-Type") != "application/json" {
				http.Error(w, "request mismatch", 400)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: ok\\n\\n")
		case "/v1/magpie/route":
			w.WriteHeader(http.StatusBadGateway)
			io.WriteString(w, "route failure")
		default:
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()
	t.Setenv("MAGPIE_ADDR", strings.TrimPrefix(upstream.URL, "http://"))
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://page.invalid/"+path, strings.NewReader(body))
		if method == http.MethodPost {
			r.Header.Set("X-Magpie-Page", "fingerprint")
			r.Header.Set("X-Magpie-Session", "session-fixture")
		}
		w := httptest.NewRecorder()
		mobilePageGateway(w, r, root, strings.TrimPrefix(r.URL.Path, "/"))
		return w
	}
	if w := call(http.MethodOptions, "v1/models", ""); w.Code != http.StatusNoContent {
		t.Fatalf("options: %d", w.Code)
	}
	before := calls
	if w := call(http.MethodGet, "v1/models?kept=1", ""); w.Code != 200 || w.Body.Len() == 0 {
		t.Fatalf("models: %d %s", w.Code, w.Body.String())
	}
	if calls != before+1 {
		t.Fatalf("models calls: %d", calls-before)
	}
	if w := call(http.MethodGet, "v1/models?invalid=1", ""); w.Code != http.StatusBadGateway || strings.Contains(w.Body.String(), "catalog unavailable") {
		t.Fatalf("malformed model catalog was accepted or leaked: %d", w.Code)
	}
	if w := call(http.MethodGet, "v1/magpie/quotas?kept=1", ""); w.Code != 200 || w.Body.Len() == 0 {
		t.Fatalf("quotas: %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPost, "v1/responses?probe=1", `{"model":"fixture/text"}`); w.Code != 200 || w.Body.Len() == 0 || w.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("responses: %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodGet, "v1/magpie/route", ""); w.Code != http.StatusBadGateway || w.Body.Len() == 0 {
		t.Fatalf("route: %d %s", w.Code, w.Body.String())
	}
	t.Setenv("MAGPIE_ADDR", "127.0.0.1:1")
	if w := call(http.MethodGet, "v1/models?kept=1", ""); w.Code != http.StatusBadGateway || w.Body.Len() == 0 {
		t.Fatalf("network: %d %s", w.Code, w.Body.String())
	}
}

func mobileRunPage(t *testing.T, root, checks string) (http.Handler, string) {
	t.Helper()
	data, err := json.Marshal(plugin.List{Plugins: []plugin.Entry{{Spec: root, Options: map[string]any{"port": 4567}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plugin.ListPath(), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.LoadNow(); err != nil {
		t.Fatal(err)
	}
	h := serviceMux(true)
	page := listed(t, h)
	base := strings.TrimSuffix(page.URL, "index.html") + page.Service
	mobilePageResponse(t, h, page.URL, "", 200)
	first := mobilePageResponse(t, h, base+"?lang=zh&provider=fixture", "", 200)
	if plugin.IOSFingerprintVerified(root) {
		html := first.Body.String()
		if strings.Count(html, "<script") != 1 || !strings.Contains(html, `src="./_runtime.js"`) || !strings.Contains(html, `role="status"`) || strings.Contains(html, `id="root"`) {
			t.Fatal("Fingerprint UI must mount only after the service has loaded history and issued the page token")
		}
	}
	runtime := mobilePageResponse(t, h, base+"_runtime.js", "null", 200).Body.String()
	server := httptest.NewServer(h)
	defer server.Close()
	setup := `const assert = require('node:assert/strict')
const crypto = require('node:crypto').webcrypto
const location = new URL(process.argv[2])
const document = {
  writes:[],createElement:()=>({}),documentElement:{append:el=>assert.fail(el.textContent)},
  open(){assert.equal(this.writes.length,0)},addEventListener(){},
  write(html){this.writes.push(html)},close(){}
}
const window = {setInterval:(...args)=>setInterval(...args).unref(),fetch:(url,init)=>{
  assert.equal(new URL(url).origin,location.origin)
  assert.equal(init.credentials,'omit')
  const headers = new Headers(init.headers)
  headers.set('Origin','null')
  return fetch(url,{...init,headers})
}}
;`
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--input-type=commonjs", "-", server.URL+base+"?lang=zh&provider=fixture")
	cmd.Stdin = strings.NewReader(setup + strings.Replace(runtime, "ready.then(render).catch(fail);", "ready.then(render).then(async html=>{"+checks+"\nconsole.log('done')}).catch(e=>{console.error(e);process.exitCode=1});", 1))
	if output, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(output), "done") {
		t.Fatalf("page runtime: %v %s", err, output)
	}
	return h, base
}

func TestMobileMarketPageFingerprintProxy(t *testing.T) {
	for version, digest := range map[string]string{"09": "e7ffd4a49d0f20d15c8e8fd0544005be4a5af101003b5742d527be6e21ba7765", "10": "a0e5ab2e75b6505b31f5d4ed964077e0b286b106cf1e18261afb665969383f34"} {
		t.Run(version, func(t *testing.T) {
			home := t.TempDir()
			for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
				t.Setenv(key, home)
			}
			root := mobilePageArchive(t, "MAGPIE_TEST_FINGERPRINT_"+version+"_TGZ", digest)
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Error("page credentials leaked")
				}
				switch r.URL.RequestURI() {
				case "/v1/models":
					calls++
					if calls > 1 {
						http.NotFound(w, r)
						return
					}
					io.WriteString(w, `{"data":[{"id":"fixture/text","owned_by":"fixture"}]}`)
				case "/v1/magpie/quotas?kept=1":
					io.WriteString(w, `{"data":[]}`)
				default:
					t.Error("unexpected gateway path")
					http.NotFound(w, r)
				}
			}))
			defer upstream.Close()
			t.Setenv("MAGPIE_ADDR", strings.TrimPrefix(upstream.URL, "http://"))
			h, base := mobileRunPage(t, root, `
assert.match(html,/window\.__FINGERPRINT__=/)
const bootstrap=JSON.parse(html.match(/window\.__FINGERPRINT__=(.+?)<\/script>/)[1])
assert.equal(bootstrap.initialProvider,'fixture')
assert.equal(bootstrap.lang,'zh')
assert.equal(document.writes.length,1)
assert.match(document.writes[0],/<div id="root">/)
assert.equal(document.writes[0].match(/<script type="module"/g)?.length,1)
assert.doesNotMatch(document.writes[0],/window\.__FINGERPRINT__=|_runtime\.js/)
assert.equal((await window.fetch('api/bootstrap',{headers:{Authorization:'Bearer invalid'}})).status,401)
const fetchCatalog=async()=> (await window.fetch(new URL('api/bootstrap',location),{headers:{authorization:'Bearer '+window.__FINGERPRINT__.token}})).json()
const result=await fetchCatalog()
assert.equal(result.gateway.reachable,true,result.gateway.error)
assert.equal(result.models[0]?.id,'fixture/text')
const after=await fetchCatalog()
assert.equal(after.gateway.reachable,false)
assert.match(after.gateway.error,/HTTP 404/)
`)
			mobilePageResponse(t, h, base+"_gateway/v1/magpie/accounts", "null", 404)
			if err := os.WriteFile(filepath.Join(root, "page", "icon.svg"), []byte("<svg/>"), 0600); err != nil {
				t.Fatal(err)
			}
			mobilePageResponse(t, h, base+"_gateway/v1/models", "null", 404)
		})
	}
}

func TestMobileMarketPageNodeService(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, home)
	}
	root := mobilePageArchive(t, "MAGPIE_TEST_MODEL_QUOTA_TGZ", "d56a676505cb32cf02c3e7f2cb90efe6e5b0206889e0962b95b7d661ce3caa35")
	h, base := mobileRunPage(t, root, `
assert.match(html,/name="magpie-quota-key" content="[a-zA-Z0-9_-]{32}"/)
const ping=await (await window.fetch('api/ping')).json()
assert.equal(ping.port,4567)
assert.equal(ping.service,'magpie-model-quota')
assert.equal((await window.fetch('api/report')).status,401)
`)
	mobilePageResponse(t, h, base+"app.js", "null", 200)
	mobilePageResponse(t, h, base+"_gateway/v1/models", "null", 404)
}
