package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/yetone/magpie/internal/settings"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMobileProviderPageCallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("MAGPIE_PLUGIN_MARKET", "off")
	manifest := []byte(`{"name":"page-local","version":"1.0.0","keywords":["opencode-plugin"],"main":"./main.mjs","magpie":{"name":"Page","page":{"title":"Local","file":"gui/start.html","service":{"port":37234,"option":"port"}}}}`)
	files := map[string][]byte{"package.json": manifest, "gui/start.html": []byte(`<title>Local</title>`), "main.mjs": []byte(`import {createServer} from 'node:http'
export default async function Plugin(ctx, opts) {
  let count=0
  const service=createServer((req,res)=>{
    if (req.url==='/status') return res.end(String(count))
    const cb=createServer((request,reply)=>{
      if (new URL(request.url,'http://localhost').searchParams.get('state')!=='right')return reply.writeHead(400).end()
      count++
      reply.writeHead(200).end('done')
    })
    cb.listen(0,'127.0.0.1',()=>res.end(String(cb.address().port)))
  })
  service.listen(opts.port,'127.0.0.1')
  return {auth:{provider:'page-local',methods:[]}}
}`)}
	meta := iosNPMManifestMap(manifest)
	pkg := IOSPackageBundle{Name: "page-local", Version: "1.0.0", Manifest: meta, ManifestData: manifest, Entry: iosNPMModuleEntry(meta, files), Files: files}
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+IOSNPMBundleDigest(pkg))
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(os.MkdirAll(root, 0700))
	check(BuildIOSPluginBundle(root, pkg, "magpie.generated.cjs"))
	list, err := json.Marshal(List{Plugins: []Entry{{Spec: root}}})
	check(err)
	check(os.WriteFile(ListPath(), list, 0600))
	t.Cleanup(func() { IOSPackageRuntimeChanged(root) })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	request := func(path string) string {
		res, data, err := IOSModuleRequest(ctx, root, root, 37234, map[string]any{"url": path, "method": "POST"})
		check(err)
		if res.Status != 200 {
			t.Fatal(res.Status)
		}
		return string(data)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 3 * time.Second}
	for n := 1; n <= 2; n++ {
		port := request("/start")
		for i, state := range []string{"wrong", "right"} {
			req, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+port+"/return?code=fixture&state="+state, nil)
			check(err)
			req.Host = "localhost:" + port
			res, err := client.Do(req)
			check(err)
			res.Body.Close()
			if res.StatusCode != []int{400, 200}[i] {
				t.Fatal(res.StatusCode)
			}
		}
		if request("/status") != fmt.Sprint(n) {
			t.Fatal("page lost state")
		}
	}
	mobileHTTPServers.Lock()
	defer mobileHTTPServers.Unlock()
	for _, s := range mobileHTTPServers.byID {
		if s.page != nil && s.page.spec == root {
			t.Fatal("page callback retained")
		}
	}
}
