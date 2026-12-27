package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

const iosFSCpNodeFixtureFile = "fs-cp-node22.cjs"

func TestIOSNode22FSCPSyncDifferential(t *testing.T) {
	body := `const fs=require('node:fs');
const path=require('node:path');
const base=process.argv[2]||'/data/fs-cp-node22';
const code=operation=>{try{operation();return 'ok'}catch(error){return error.code||error.name||'unknown'}};
const sourceFile=path.join(base,'source.txt');
const copiedFile=path.join(base,'copied.txt');
const sourceDir=path.join(base,'tree');
const mergedDir=path.join(base,'merged');
fs.mkdirSync(path.join(sourceDir,'nested'),{recursive:true});
fs.mkdirSync(path.join(sourceDir,'empty'));
fs.writeFileSync(sourceFile,'snapshot bytes');
fs.writeFileSync(path.join(sourceDir,'nested','entry.txt'),'tree value');
const fileCopy=code(()=>fs.cpSync(sourceFile,copiedFile));
fs.writeFileSync(path.join(base,'existing.txt'),'original');
const forceFalse=code(()=>fs.cpSync(sourceFile,path.join(base,'existing.txt'),{force:false}));
const forceFalseContents=fs.readFileSync(path.join(base,'existing.txt'),'utf8');
const forceAndError=code(()=>fs.cpSync(sourceFile,path.join(base,'existing.txt'),{force:true,errorOnExist:true}));
const forceAndErrorContents=fs.readFileSync(path.join(base,'existing.txt'),'utf8');
fs.writeFileSync(path.join(base,'existing-error.txt'),'keep');
const errorOnExist=code(()=>fs.cpSync(sourceFile,path.join(base,'existing-error.txt'),{force:false,errorOnExist:true}));
const errorOnExistContents=fs.readFileSync(path.join(base,'existing-error.txt'),'utf8');
const nonRecursive=code(()=>fs.cpSync(sourceDir,path.join(base,'not-recursive')));
const recursive=code(()=>fs.cpSync(sourceDir,path.join(base,'recursive-copy'),{recursive:true}));
fs.mkdirSync(mergedDir);
fs.mkdirSync(path.join(mergedDir,'nested'));
fs.writeFileSync(path.join(mergedDir,'nested','entry.txt'),'keep existing');
const recursiveMerge=code(()=>fs.cpSync(sourceDir,mergedDir,{recursive:true,force:false}));
const missingSource=code(()=>fs.cpSync(path.join(base,'missing.txt'),path.join(base,'missing-copy.txt')));
return {
  fileCopy,fileContents:fs.readFileSync(copiedFile,'utf8'),
  forceFalse,forceFalseContents,forceAndError,forceAndErrorContents,
  errorOnExist,errorOnExistContents,nonRecursive,recursive,
  recursiveContents:fs.readFileSync(path.join(base,'recursive-copy','nested','entry.txt'),'utf8'),
  recursiveEmpty:fs.statSync(path.join(base,'recursive-copy','empty')).isDirectory(),
  recursiveMerge,mergeExisting:fs.readFileSync(path.join(mergedDir,'nested','entry.txt'),'utf8'),
  mergeNew:fs.existsSync(path.join(mergedDir,'empty')),missingSource
};`
	reference := t.TempDir()
	referenceBase := filepath.Join(reference, "runtime")
	nodeSource := `(async()=>{` + body + `})().then(value=>process.stdout.write(JSON.stringify(value))).catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	if err := os.WriteFile(filepath.Join(reference, iosFSCpNodeFixtureFile), []byte(nodeSource), 0600); err != nil {
		t.Fatal(err)
	}
	want := iosNode22Strict(t, reference, iosFSCpNodeFixtureFile, referenceBase)
	iosSource := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{` + body + `})())`
	root := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	vm, err := mobileLoadScoped(ctx, iosSource, filepath.Join(root, "bundle.js"), root)
	if err != nil {
		t.Fatalf("load fs cp fixture: %v", err)
	}
	var result struct {
		Body string `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
		t.Fatalf("run fs cp fixture: %v", err)
	}
	if result.Body != want {
		t.Fatalf("Node 22 fs.cpSync mismatch: Node=%s iPhone=%s", want, result.Body)
	}
}

func TestIOSNPMFSCPSyncRejectsSymlinkSource(t *testing.T) {
	root := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	name, ok := iosPackageManifestName(root)
	if !ok {
		t.Fatal("plugin fixture manifest was not recognized")
	}
	dataRoot := filepath.Join(settings.Dir(), "ios-plugins", iosDataFolder(iosBundleStorageKey(root, name)))
	if err := os.MkdirAll(dataRoot, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/outside/source", filepath.Join(dataRoot, "link")); err != nil {
		t.Fatalf("create symlink fixture: %v", err)
	}
	source := `module.exports.onRequest=async()=>JSON.stringify({symlinkSource:(()=>{try{require('node:fs').cpSync('/data/link','/data/copy');return 'ok'}catch(error){return error.code||error.name}})()})`
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	vm, err := mobileLoadScoped(ctx, source, filepath.Join(root, "bundle.js"), root)
	if err != nil {
		t.Fatalf("load symlink cp fixture: %v", err)
	}
	var result struct {
		Body string `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
		t.Fatalf("run symlink cp fixture: %v", err)
	}
	if result.Body != `{"symlinkSource":"EACCES"}` {
		t.Fatalf("fs.cpSync followed or accepted a symlink: %s", result.Body)
	}
}

func TestIOSNPMFSCPSyncSandboxAndUnsupportedOptions(t *testing.T) {
	source := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{
const fs=require('node:fs');
const base='/data/fs-cp-sandbox';
const source=base+'/source.txt';
const code=operation=>{try{operation();return 'ok'}catch(error){return error.code||error.name||'unknown'}};
fs.mkdirSync(base,{recursive:true});
fs.writeFileSync(source,'safe');
return {
  packageSource:code(()=>fs.cpSync('/package/package.json',base+'/package-copy')),
  packageDestination:code(()=>fs.cpSync(source,'/package/copy')),
  hostSource:code(()=>fs.cpSync('/outside/source',base+'/host-copy')),
  hostDestination:code(()=>fs.cpSync(source,'/outside/copy')),
  traversal:code(()=>fs.cpSync('/data/../package/package.json',base+'/traversal-copy')),
  dataRootSource:code(()=>fs.cpSync('/data',base+'/root-copy',{recursive:true})),
  dataRootDestination:code(()=>fs.cpSync(source,'/data')),
  preserveTimestamps:code(()=>fs.cpSync(source,base+'/timestamps',{preserveTimestamps:true})),
  symlinkOptions:code(()=>fs.cpSync(source,base+'/dereference',{dereference:true}))
};
})())`
	got := iosFSPromisesRuntime(t, source)
	var actual map[string]any
	if err := json.Unmarshal([]byte(got), &actual); err != nil {
		t.Fatalf("decode fs cp sandbox matrix %q: %v", got, err)
	}
	want := map[string]any{
		"packageSource": "EROFS", "packageDestination": "EROFS",
		"hostSource": "EACCES", "hostDestination": "EACCES", "traversal": "EACCES",
		"dataRootSource": "EROFS", "dataRootDestination": "EROFS",
		"preserveTimestamps": "ERR_FS_CP_UNSUPPORTED_OPTION", "symlinkOptions": "ERR_FS_CP_UNSUPPORTED_OPTION",
	}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("iPhone fs.cpSync sandbox contract mismatch: want=%v got=%v", want, actual)
	}
}
