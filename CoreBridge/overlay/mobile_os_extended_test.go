package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestIOSNPMNodeOSTmpdirIsolated(t *testing.T) {
	fixture, dataDir := iosDataFixture(t)
	if _, err := os.Lstat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("plugin data was created before tmpdir call: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	source := `module.exports.onRequest = () => {
const os=require('node:os'), fs=require('node:fs')
const tmp=os.tmpdir()
fs.writeFileSync(tmp+'/probe','first')
let userInfo='ok'
try { os.userInfo() } catch (error) { userInfo=error.code }
return {tmp, parallelism:os.availableParallelism(), userInfo}
}`
	vm, err := mobileLoadScoped(ctx, source, fixture.file, fixture.bundleRoot)
	if err != nil {
		t.Fatal(err)
	}
	var first struct {
		Body struct {
			Tmp         string `json:"tmp"`
			Parallelism int    `json:"parallelism"`
			UserInfo    string `json:"userInfo"`
		} `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &first); err != nil {
		t.Fatal(err)
	}
	if first.Body.Tmp != "/data/.magpie-tmp" || first.Body.Parallelism != runtime.GOMAXPROCS(0) || first.Body.UserInfo != "ENOTSUP" {
		t.Fatalf("unexpected os sandbox semantics: %+v", first.Body)
	}
	info, err := os.Stat(filepath.Join(dataDir, ".magpie-tmp"))
	if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		t.Fatalf("tmpdir was not created inside plugin data: %v %v", info, err)
	}
	if contents, err := os.ReadFile(filepath.Join(dataDir, ".magpie-tmp", "probe")); err != nil || string(contents) != "first" {
		t.Fatalf("tmpdir is not writable: %q %v", contents, err)
	}
	otherRoot := filepath.Join(filepath.Dir(fixture.bundleRoot), "bundle-"+strings.Repeat("b", 64))
	if err := os.MkdirAll(otherRoot, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherRoot, "package.json"), []byte(`{"name":"other","main":"bundle.js"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherRoot, "bundle.js"), []byte("module.exports={}"), 0600); err != nil {
		t.Fatal(err)
	}
	otherVM, err := mobileLoadScoped(ctx, `module.exports.onRequest = () => { const os=require('os'), fs=require('fs'), tmp=os.tmpdir(); fs.writeFileSync(tmp+'/probe','other'); return tmp }`, filepath.Join(otherRoot, "bundle.js"), otherRoot)
	if err != nil {
		t.Fatal(err)
	}
	var other struct {
		Body string `json:"body"`
	}
	if err := otherVM.call(ctx, "onRequest", map[string]any{}, &other); err != nil || other.Body != first.Body.Tmp {
		t.Fatalf("other plugin tmpdir result: %+v %v", other, err)
	}
	otherData := filepath.Join(filepath.Dir(dataDir), fmt.Sprintf("data-%x", sha256.Sum256([]byte("package:other"))))
	if contents, err := os.ReadFile(filepath.Join(otherData, ".magpie-tmp", "probe")); err != nil || string(contents) != "other" {
		t.Fatalf("other plugin temp data missing: %q %v", contents, err)
	}
	if contents, err := os.ReadFile(filepath.Join(dataDir, ".magpie-tmp", "probe")); err != nil || string(contents) != "first" {
		t.Fatalf("other plugin changed existing temp data: %q %v", contents, err)
	}
}

func TestIOSNPMNodeOSWorkerTmpdirDenied(t *testing.T) {
	root, vm := iosWorkerFixture(t, "return {}")
	iosWorkerFile(t, root, "tmpdir.js", `try { process.stdout.write(require('node:os').tmpdir()) } catch (error) { process.stderr.write('tmpdir:'+error.code) }`)
	raw, err := vm.startWorker("run", `["tmpdir.js"]`)
	if err != nil {
		t.Fatal(err)
	}
	var result iosWorkerResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	if result.Stdout != "" || result.Stderr != "tmpdir:EACCES" {
		t.Fatalf("Worker must report denied tmpdir access, not a fake path: %+v", result)
	}
}
