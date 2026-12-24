package plugin

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func iosNode22(t *testing.T, directory string, args ...string) string {
	t.Helper()
	binary, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node 22 is required for this differential test")
	}
	version, err := exec.Command(binary, "--version").Output()
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(version)), "v22.") {
		t.Skip("Node 22 is required for this differential test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = directory
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node 22 reference failed: %v: %s", err, output)
	}
	return string(output)
}

func iosNode22Write(t *testing.T, root, name, source string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestIOSNode22ExportsDifferential(t *testing.T) {
	_, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	root := vm.bundleRoot
	reference := t.TempDir()
	files := map[string]string{
		"node_modules/conditions-fixture/package.json":       `{"types":"./types.d.ts","exports":{".":{"types":"./types.d.ts","browser":{"import":"./browser.mjs","require":"./browser.cjs"},"node":{"import":"./node.mjs","require":"./node.cjs"},"default":"./default.cjs"},"./feature/*":{"browser":{"import":"./features/*.mjs","require":"./features/*.cjs"},"default":"./features/default.cjs"}}}`,
		"node_modules/conditions-fixture/types.d.ts":         `export declare const value: string`,
		"node_modules/conditions-fixture/browser.mjs":        `export default 'browser-import'`,
		"node_modules/conditions-fixture/browser.cjs":        `module.exports='browser-require'`,
		"node_modules/conditions-fixture/node.mjs":           `export default 'node-import'`,
		"node_modules/conditions-fixture/node.cjs":           `module.exports='node-require'`,
		"node_modules/conditions-fixture/default.cjs":        `module.exports='default'`,
		"node_modules/conditions-fixture/features/alpha.mjs": `export default 'browser-feature-import'`,
		"node_modules/conditions-fixture/features/alpha.cjs": `module.exports='browser-feature-require'`,
		"main.mjs": `import root from 'conditions-fixture'; import feature from 'conditions-fixture/feature/alpha'; process.stdout.write(JSON.stringify({root,feature}))`,
		"main.cjs": `const root=require('conditions-fixture'); const feature=require('conditions-fixture/feature/alpha'); process.stdout.write(JSON.stringify({root,feature}))`,
	}
	for _, directory := range []string{"node_modules/conditions-fixture", "node_modules/conditions-fixture/features"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(directory)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, source := range files {
		iosWorkerFile(t, root, name, source)
		iosNode22Write(t, reference, name, source)
	}
	for _, name := range []string{"main.mjs", "main.cjs"} {
		t.Run(name, func(t *testing.T) {
			want := iosNode22(t, reference, "--conditions=browser", name)
			raw, err := vm.startWorker("run", `["`+name+`"]`)
			var result iosWorkerResult
			if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
				t.Fatalf("iPhone runtime failed for %s: %s: %v", name, raw, err)
			}
			if result.Stdout != want {
				t.Fatalf("Node 22 mismatch for %s: Node=%q iPhone=%q", name, want, result.Stdout)
			}
		})
	}
	if err := os.MkdirAll(filepath.Join(root, "node_modules", "types-only"), 0700); err != nil {
		t.Fatal(err)
	}
	iosWorkerFile(t, root, "node_modules/types-only/package.json", `{"types":"./index.d.ts","exports":{"types":"./index.d.ts"}}`)
	iosWorkerFile(t, root, "node_modules/types-only/index.d.ts", `export declare const value: string`)
	iosWorkerFile(t, root, "types-only.mjs", `import value from 'types-only'; process.stdout.write(String(value))`)
	iosNode22Write(t, reference, "node_modules/types-only/package.json", `{"types":"./index.d.ts","exports":{"types":"./index.d.ts"}}`)
	iosNode22Write(t, reference, "node_modules/types-only/index.d.ts", `export declare const value: string`)
	iosNode22Write(t, reference, "types-only.mjs", `import value from 'types-only'; process.stdout.write(String(value))`)
	if _, err := vm.startWorker("run", `["types-only.mjs"]`); err == nil {
		t.Fatal("runtime selected a declaration-only types condition")
	}
	if output := iosNode22(t, reference, "--conditions=browser", "-e", `try { require('types-only'); process.exitCode=1 } catch (error) { if (error.code !== 'ERR_PACKAGE_PATH_NOT_EXPORTED') process.exitCode=2 }`); output != "" {
		t.Fatalf("unexpected Node 22 type-only export output: %q", output)
	}
}

func TestIOSNode22CoreModuleDifferential(t *testing.T) {
	cases := map[string]string{
		"path-url-querystring": `const path=require('node:path/posix'), url=require('node:url'), query=require('node:querystring'); const parsed=query.parse('tag=a+b&tag=%2B&empty'); const address=new url.URL('https://example.test/a/../b?tag=a+b&tag=%2B'); return {normalized:path.normalize('../a//b/../c'),relative:path.relative('/a/b','/a/c'),parsed:parsed.tag,empty:parsed.empty,search:address.searchParams.getAll('tag'),base:path.basename('/tmp/archive.tar.gz','.gz')}`,
		"events-util-assert":   `const events=require('node:events'), util=require('node:util'), assert=require('node:assert/strict'); const bus=new events.EventEmitter(), ready=events.once(bus,'ready'); bus.emit('ready','ok',4); const args=await ready; assert.deepStrictEqual(args,['ok',4]); return {count:bus.listenerCount('ready'),format:util.format('%s:%d','ok',4),type:util.types.isMap(new Map())}`,
		"buffer-stream-web":    `const consumers=require('node:stream/consumers'), {ReadableStream}=require('node:stream/web'); const bytes=Buffer.concat([Buffer.from('a'),Buffer.from('汉')]); const stream=new ReadableStream({start(controller){controller.enqueue(bytes);controller.close()}}); return {hex:bytes.toString('hex'),length:Buffer.byteLength('a汉'),text:await consumers.text(stream)}`,
		"fetch-constructors":   `const headers=new Headers({'X-Test':'value'}); const request=new Request('https://example.test/path',{method:'POST',headers,body:'payload',duplex:'half'}); const response=new Response(await request.text(),{status:201,headers}); return {method:request.method,url:new URL(request.url).pathname,header:response.headers.get('x-test'),status:response.status,text:await response.text()}`,
		"crypto-pure":          `const crypto=require('node:crypto'); const hash=crypto.createHash('sha256').update('module-diff').digest('hex'); const subtle=crypto.webcrypto.subtle; const digest=Buffer.from(await subtle.digest('SHA-256',Buffer.from('module-diff'))).toString('hex'); return {hash,digest,equal:crypto.timingSafeEqual(Buffer.from([1,2]),Buffer.from([1,2]))}`,
		"zlib-roundtrip":       `const zlib=require('node:zlib'); const input=Buffer.from('zlib boundary ✓'); const gzip=zlib.gzipSync(input); const deflate=zlib.deflateSync(input); return {gzip:zlib.gunzipSync(gzip).toString(),deflate:zlib.inflateSync(deflate).toString(),raw:zlib.inflateRawSync(zlib.deflateRawSync(input)).toString()}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			root, err := os.MkdirTemp("", "magpie-node22-diff-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(root)
			if err := os.MkdirAll(filepath.Join(root, "node_modules"), 0700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			commandSource := `(async()=>{` + body + `})().then(value=>process.stdout.write(JSON.stringify(value))).catch(error=>{process.stderr.write(String(error));process.exitCode=1})`
			want := iosNode22(t, root, "-e", commandSource)
			vm, err := mobileLoad(ctx, `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{`+body+`})())`, "")
			if err != nil {
				t.Fatal(err)
			}
			var result struct{ Body string }
			if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
				t.Fatalf("iPhone runtime execution failed: %v", err)
			}
			if result.Body != want {
				t.Fatalf("Node 22 mismatch: Node=%s iPhone=%s", want, result.Body)
			}
		})
	}
}
