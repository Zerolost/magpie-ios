package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const iosFSPromisesCpNodeFixtureFile = "fs-promises-cp-node22.cjs"

func TestIOSNode22FSPromisesCPDifferential(t *testing.T) {
	body := `const p=require('node:fs/promises');
const path=require('node:path');
const base=process.argv[2]||'/data/fs-promises-cp-node22';
const outcome=async operation=>{try{await operation();return 'ok'}catch(error){return error.code||error.name||'unknown'}};
const sourceFile=path.join(base,'source.txt');
const copiedFile=path.join(base,'copied.txt');
const sourceDir=path.join(base,'tree');
const mergedDir=path.join(base,'merged');
await p.mkdir(path.join(sourceDir,'nested'),{recursive:true});
await p.mkdir(path.join(sourceDir,'empty'));
await p.writeFile(sourceFile,'snapshot bytes');
await p.writeFile(path.join(sourceDir,'nested','entry.txt'),'tree value');
const filePromise=p.cp(sourceFile,copiedFile);
const fileValue=await filePromise;
await p.writeFile(path.join(base,'existing.txt'),'original');
const forceFalse=await outcome(()=>p.cp(sourceFile,path.join(base,'existing.txt'),{force:false}));
const forceFalseContents=await p.readFile(path.join(base,'existing.txt'),'utf8');
const forceAndError=await outcome(()=>p.cp(sourceFile,path.join(base,'existing.txt'),{force:true,errorOnExist:true}));
const forceAndErrorContents=await p.readFile(path.join(base,'existing.txt'),'utf8');
await p.writeFile(path.join(base,'existing-error.txt'),'keep');
const errorOnExist=await outcome(()=>p.cp(sourceFile,path.join(base,'existing-error.txt'),{force:false,errorOnExist:true}));
const errorOnExistContents=await p.readFile(path.join(base,'existing-error.txt'),'utf8');
const nonRecursive=await outcome(()=>p.cp(sourceDir,path.join(base,'not-recursive')));
const recursivePromise=p.cp(sourceDir,path.join(base,'recursive-copy'),{recursive:true});
const recursiveValue=await recursivePromise;
await p.mkdir(mergedDir);
await p.mkdir(path.join(mergedDir,'nested'));
await p.writeFile(path.join(mergedDir,'nested','entry.txt'),'keep existing');
const recursiveMerge=await outcome(()=>p.cp(sourceDir,mergedDir,{recursive:true,force:false}));
const missingSource=await outcome(()=>p.cp(path.join(base,'missing.txt'),path.join(base,'missing-copy.txt')));
return {
  cpType:typeof p.cp,
  filePromise:filePromise instanceof Promise,
  fileResolvedUndefined:fileValue===undefined,
  fileContents:await p.readFile(copiedFile,'utf8'),
  forceFalse,forceFalseContents,forceAndError,forceAndErrorContents,
  errorOnExist,errorOnExistContents,nonRecursive,
  recursivePromise:recursivePromise instanceof Promise,
  recursiveResolvedUndefined:recursiveValue===undefined,
  recursiveContents:await p.readFile(path.join(base,'recursive-copy','nested','entry.txt'),'utf8'),
  recursiveEmpty:(await p.stat(path.join(base,'recursive-copy','empty'))).isDirectory(),
  recursiveMerge,mergeExisting:await p.readFile(path.join(mergedDir,'nested','entry.txt'),'utf8'),
  mergeNew:(await p.stat(path.join(mergedDir,'empty'))).isDirectory(),missingSource
};`
	reference := t.TempDir()
	referenceBase := filepath.Join(reference, "runtime")
	nodeSource := `(async()=>{` + body + `})().then(value=>process.stdout.write(JSON.stringify(value))).catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	if err := os.WriteFile(filepath.Join(reference, iosFSPromisesCpNodeFixtureFile), []byte(nodeSource), 0600); err != nil {
		t.Fatal(err)
	}
	want := iosNode22Strict(t, reference, iosFSPromisesCpNodeFixtureFile, referenceBase)
	iosSource := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{` + body + `})())`
	got := iosFSPromisesRuntime(t, iosSource)
	if got != want {
		t.Fatalf("Node 22 fs/promises.cp mismatch: Node=%s iPhone=%s", want, got)
	}

	sandboxSource := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{
const p=require('node:fs/promises');
const base='/data/fs-promises-cp-sandbox';
const source=base+'/source.txt';
const code=async operation=>{try{await operation();return 'ok'}catch(error){return error.code||error.name||'unknown'}};
await p.mkdir(base,{recursive:true});
await p.writeFile(source,'safe');
const unsupportedPromise=p.cp(source,base+'/timestamps',{preserveTimestamps:true});
const unsupportedPromiseStatus=unsupportedPromise instanceof Promise;
const preserveTimestamps=await unsupportedPromise.then(()=> 'ok',error=>error.code||error.name||'unknown');
return {
  packageSource:await code(()=>p.cp('/package/package.json',base+'/package-copy')),
  packageDestination:await code(()=>p.cp(source,'/package/copy')),
  hostSource:await code(()=>p.cp('/outside/source',base+'/host-copy')),
  hostDestination:await code(()=>p.cp(source,'/outside/copy')),
  traversal:await code(()=>p.cp('/data/../package/package.json',base+'/traversal-copy')),
  dataRootSource:await code(()=>p.cp('/data',base+'/root-copy',{recursive:true})),
  dataRootDestination:await code(()=>p.cp(source,'/data')),
  unsupportedPromiseStatus,preserveTimestamps,
  dereference:await code(()=>p.cp(source,base+'/dereference',{dereference:true})),
  verbatimSymlinks:await code(()=>p.cp(source,base+'/verbatim',{verbatimSymlinks:true})),
  filter:await code(()=>p.cp(source,base+'/filter',{filter:()=>true}))
};
})())`
	gotSandbox := iosFSPromisesRuntime(t, sandboxSource)
	var actual map[string]any
	if err := json.Unmarshal([]byte(gotSandbox), &actual); err != nil {
		t.Fatalf("decode fs/promises.cp sandbox matrix %q: %v", gotSandbox, err)
	}
	wantSandbox := map[string]any{
		"packageSource": "EROFS", "packageDestination": "EROFS",
		"hostSource": "EACCES", "hostDestination": "EACCES", "traversal": "EACCES",
		"dataRootSource": "EROFS", "dataRootDestination": "EROFS",
		"unsupportedPromiseStatus": true, "preserveTimestamps": "ERR_FS_CP_UNSUPPORTED_OPTION",
		"dereference": "ERR_FS_CP_UNSUPPORTED_OPTION", "verbatimSymlinks": "ERR_FS_CP_UNSUPPORTED_OPTION",
		"filter": "ERR_FS_CP_UNSUPPORTED_OPTION",
	}
	if !reflect.DeepEqual(actual, wantSandbox) {
		t.Fatalf("iPhone fs/promises.cp sandbox contract mismatch: want=%v got=%v", wantSandbox, actual)
	}
}
