package gui

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/plugin"
	"github.com/yetone/magpie/internal/settings"
)

func TestMobileMarketHostedPageReadOnly(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("MAGPIE_IOS_GATEWAY", "1")
	t.Setenv("MAGPIE_PLUGIN_MARKET", "off")
	const name = "@fixture/hosted-reader"
	const spec = name + "@1.0.0"
	manifest := []byte(`{"name":"@fixture/hosted-reader","version":"1.0.0","main":"./main.mjs","keywords":["opencode-plugin"],"magpie":{"page":{"title":"Reader","file":"gui/start.html","service":{"port":37240,"option":"port"}}}}`)
	var meta map[string]json.RawMessage
	if err := json.Unmarshal(manifest, &meta); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"package.json":   manifest,
		"gui/start.html": []byte(`<script src="_magpie/bridge.js"></script><script src="start.js" defer></script>`),
		"gui/start.js":   []byte(`magpie.ready.then(()=>location.replace(new URL('ui',magpie.service)))`),
		"gui/view.html":  []byte(`<link rel="stylesheet" href="assets/view.css"><script src="assets/view.js" defer></script>`),
		"gui/view.css":   []byte(`body{color:navy}`),
		"gui/view.js":    []byte(`fetch('api/state',{headers:{'X-View':'reader'},credentials:'omit'})`),
		"main.mjs": []byte(`import {createServer} from 'node:http'
import {readFile} from 'node:fs/promises'
import {fileURLToPath} from 'node:url'
export default async function Reader(ctx, options) {
  const resources = {'/ui':['view.html','text/html'],'/assets/view.js':['view.js','text/javascript'],'/assets/view.css':['view.css','text/css']}
  let visited = false
  const server = createServer(async (req,res)=>{
    if(req.method !== 'GET' || req.headers.host !== '127.0.0.1:37241') return res.writeHead(403).end()
    if(req.url === '/api/state') {
      if(!visited || req.headers.origin !== 'null' || req.headers['x-view'] !== 'reader' || req.headers['x-magpie-private']) return res.writeHead(403).end()
      return res.writeHead(200,{'Content-Type':'application/json'}).end('{"items":[]}')
    }
    const pair = resources[req.url]
    if(!pair) return res.writeHead(404).end()
    if(req.url === '/ui') {
      visited = true
      res.setHeader('Content-Security-Policy',"default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'")
    }
    const path = fileURLToPath(new URL('./gui/'+pair[0],import.meta.url))
    res.writeHead(200,{'content-type':pair[1]}).end(await readFile(path))
  })
  await new Promise((ok,fail)=>{server.once('error',fail);server.once('listening',ok);server.listen(options.port,'127.0.0.1')})
  return {}
}`),
	}
	bundle := plugin.IOSPackageBundle{Name: name, Version: "1.0.0", Manifest: meta, ManifestData: manifest, Entry: "gui/start.html", Files: files}
	base := filepath.Join(settings.Dir(), "ios-plugins")
	root := filepath.Join(base, "bundle-"+plugin.IOSNPMBundleDigest(bundle))
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := plugin.BuildIOSPluginBundle(root, bundle, "magpie.generated.cjs"); err != nil {
		t.Fatal(err)
	}
	write := func(file string, value any) {
		t.Helper()
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(base, "npm-packages.json"), map[string]any{"packages": map[string]string{name: root}})
	write(plugin.ListPath(), plugin.List{Plugins: []plugin.Entry{{Spec: spec, Off: true, Options: map[string]any{"port": 37241}}}})
	t.Cleanup(func() { plugin.IOSPackageRuntimeChanged(spec) })
	h := serviceMux(true)
	if len(pluginPages()) != 0 {
		t.Fatal("disabled page listed")
	}
	if err := plugin.SetOff(name, false); err != nil {
		t.Fatal(err)
	}
	p := listed(t, h)
	if p.Spec != spec || p.Service != pageServicePath || !strings.HasSuffix(p.URL, "/start.html") {
		t.Fatal("bad page registration")
	}
	prefix := strings.TrimSuffix(p.URL, "start.html")
	service := prefix + p.Service
	entry := mobilePageResponse(t, h, p.URL, "", 200)
	if !strings.Contains(entry.Body.String(), "magpie.ready") || !strings.Contains(entry.Header().Get("Content-Security-Policy"), "connect-src 'none'") {
		t.Fatal("missing sandbox entry")
	}
	mobilePageResponse(t, h, service+"ui", "https://example.invalid", 403)
	mobilePageResponse(t, h, service+"api/state", "null", 403)
	ui := mobilePageResponse(t, h, service+"ui", "", 200)
	policies := ui.Header().Values("Content-Security-Policy")
	if len(policies) != 2 || !strings.Contains(policies[0], "sandbox allow-scripts;") || !strings.Contains(policies[1], "http://127.0.0.1:12345"+service) || ui.Body.String() != string(files["gui/view.html"]) {
		t.Fatal("missing hosted document or sandbox policy")
	}
	for _, name := range []string{"view.js", "view.css"} {
		got := mobilePageResponse(t, h, service+"assets/"+name, "null", 200)
		if got.Body.String() != string(files["gui/"+name]) {
			t.Fatal("hosted resource mismatch")
		}
	}
	r := httptest.NewRequest("GET", "http://127.0.0.1:12345"+service+"api/state", nil)
	r.RemoteAddr = "127.0.0.1:50000"
	r.Header.Set("Origin", "null")
	r.Header.Set("X-View", "reader")
	r.Header.Set("X-Magpie-Private", "never-forward")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != `{"items":[]}` {
		t.Fatalf("hosted read returned %d", w.Code)
	}
	if err := plugin.SetOff(name, true); err != nil {
		t.Fatal(err)
	}
	if len(pluginPages()) != 0 {
		t.Fatal("disabled page still available")
	}
}
