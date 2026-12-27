package plugin

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

func TestIOSNPMHostedModule(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	files := map[string][]byte{
		"package.json":   []byte(`{"name":"combined-local","version":"1.0.0","keywords":["opencode-plugin"],"main":"./main.mjs","magpie":{"name":"Hosted","page":{"title":"Local","file":"gui/start.html","service":{"port":37234,"option":"port"}}}}`),
		"gui/start.html": []byte(`<html><title>Local</title></html>`),
		"gui/index.txt":  []byte(`page`),
		"main.mjs": []byte(`import {createServer} from 'node:http'
import {readFile} from 'node:fs/promises'
import {fileURLToPath} from 'node:url'
export default async function Plugin(ctx,opts) {
  let count = 0
  const server = createServer(async (req,res)=>{
    const value = await readFile(fileURLToPath(new URL('./gui/index.txt',import.meta.url)),'utf8')
    res.writeHead(201, {'Content-Type':'text/plain'})
    res.write(value+':'+(++count)+':'+req.url+':')
    for await (const data of req) res.write(data)
    res.end()
  })
  await new Promise((resolve,reject)=>{server.once('error',reject);server.once('listening',resolve);server.listen(opts.port,'127.0.0.1')})
  return {auth:{provider:'combined-demo',methods:[]}}
}`),
	}
	meta := iosNPMManifestMap(files["package.json"])
	pkg := IOSPackageBundle{Name: "combined-local", Version: "1.0.0", Manifest: meta, ManifestData: files["package.json"], Entry: iosNPMModuleEntry(meta, files), Files: files}
	root := filepath.Join(settings.Dir(), "ios-plugins", "bundle-"+IOSNPMBundleDigest(pkg))
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := BuildIOSPluginBundle(root, pkg, "magpie.generated.cjs"); err != nil {
		t.Fatal(err)
	}
	entry, ok := mobileProviderEntry(root)
	if !ok || entry != filepath.Join(root, IOSPageScript) {
		t.Fatal(entry, ok)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	vm, err := mobileOpen(ctx, entry)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err = vm.call(ctx, "providerInit", map[string]any{"servicePort": 37234, "options": map[string]any{"port": 37234}}, &ids); err != nil || len(ids) != 1 || ids[0] != "combined-demo" {
		t.Fatal(err, ids)
	}
	data := map[string]any{"body": "eA==", "url": "/ui", "method": "POST", "port": 37234}
	var reply IOSModuleResponse
	for _, expected := range []string{"page:1:/ui:x", "page:2:/ui:x"} {
		if err = vm.call(ctx, "moduleHTTP", data, &reply); err != nil {
			t.Fatal(err)
		}
		raw, err := base64.StdEncoding.DecodeString(reply.Body)
		if err != nil || reply.Status != 201 || string(raw) != expected {
			t.Fatal(reply.Status, string(raw), err)
		}
	}
	data["port"] = 37235
	if err = vm.call(ctx, "moduleHTTP", data, &reply); err == nil {
		t.Fatal("foreign listener")
	}
	if _, _, err = IOSModuleRequest(ctx, root, root, 37234, data); err == nil {
		t.Fatal("unregistered module")
	}
}
