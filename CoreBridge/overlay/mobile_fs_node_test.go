package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const iosFSPromisesNodeFixtureFile = "fs-promises-node22.cjs"

func iosFSPromisesLoad(t *testing.T, ctx context.Context, root, source string) *mobileVM {
	t.Helper()
	entry := filepath.Join(root, "bundle.js")
	vm, err := mobileLoadScoped(ctx, source, entry, root)
	if err != nil {
		t.Fatalf("load fs/promises fixture at %s: %v", entry, err)
	}
	return vm
}

func iosFSPromisesCall(t *testing.T, ctx context.Context, vm *mobileVM) string {
	t.Helper()
	var result struct {
		Body string `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
		t.Fatalf("run fs/promises fixture: %v", err)
	}
	return result.Body
}

func iosFSPromisesRuntime(t *testing.T, source string) string {
	t.Helper()
	root := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return iosFSPromisesCall(t, ctx, iosFSPromisesLoad(t, ctx, root, source))
}

func TestIOSNode22FSPromisesOperationsDifferential(t *testing.T) {
	body := `const fs=require('node:fs');
const p=require('node:fs/promises');
const path=require('node:path');
const {pathToFileURL}=require('node:url');
const base=process.argv[2]||'/data/fs-promises-operations';
const dir=path.join(base,'nested');
const file=path.join(dir,'file.bin');
const copy=path.join(dir,'file.copy');
const renamed=path.join(dir,'file.renamed');
const text=path.join(dir,'message.txt');
const methods=['access','readFile','writeFile','appendFile','stat','lstat','realpath','mkdir','readdir','unlink','rm','rmdir','rename','copyFile'];
await p.mkdir(dir,{recursive:true});
await p.mkdir(path.join(base,'empty'));
const write=p.writeFile(file,new Uint8Array([9,0,255,65,9]).subarray(1,4));
const isPromise=write instanceof Promise;
await write;
await p.writeFile(text,'A漢',{encoding:'utf8'});
await p.appendFile(text,'🐟','utf8');
await p.copyFile(file,copy);
await p.rename(copy,renamed);
await p.access(file,fs.constants.R_OK|fs.constants.W_OK);
const stat=await p.stat(file);
const lstat=await p.lstat(file);
const names=(await p.readdir(dir)).sort();
const dirents=(await p.readdir(dir,{withFileTypes:true})).map(entry=>({name:entry.name,file:entry.isFile(),directory:entry.isDirectory(),link:entry.isSymbolicLink()})).sort((a,b)=>a.name.localeCompare(b.name));
await p.rmdir(path.join(base,'empty'));
const emptyRemoved=await (async()=>{try{await p.lstat(path.join(base,'empty'));return 'present'}catch(error){return error.code||error.name}})();
const canonicalBase=await p.realpath(base);
const result={
  aliases:p===fs.promises&&p===require('fs/promises'),
  methods:methods.every(name=>typeof p[name]==='function'),
  constants:p.constants.F_OK===fs.constants.F_OK&&p.constants.R_OK===fs.constants.R_OK&&p.constants.W_OK===fs.constants.W_OK&&p.constants.X_OK===fs.constants.X_OK,
  promise:isPromise,
  bytes:(await p.readFile(file)).toString('hex'),
  urlBytes:await p.readFile(pathToFileURL(file),'hex'),
  text:await p.readFile(text,{encoding:'utf8'}),
  stat:{file:stat.isFile(),directory:stat.isDirectory(),size:stat.size,lstatFile:lstat.isFile()},
  names,
  dirents,
  realpath:path.relative(canonicalBase,await p.realpath(file)),
  emptyRemoved,
  absentAfterUnlink:await (async()=>{await p.unlink(renamed);try{await p.lstat(renamed);return 'present'}catch(error){return error.code||error.name}})()
};
await p.rm(base,{recursive:true});
try { await p.stat(base); result.removed='present' } catch(error) { result.removed=error.code||error.name }
return result;`
	reference := t.TempDir()
	referenceBase := filepath.Join(reference, "runtime")
	nodeSource := `(async()=>{` + body + `})().then(value=>process.stdout.write(JSON.stringify(value))).catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	if err := os.WriteFile(filepath.Join(reference, iosFSPromisesNodeFixtureFile), []byte(nodeSource), 0600); err != nil {
		t.Fatal(err)
	}
	want := iosNode22Strict(t, reference, iosFSPromisesNodeFixtureFile, referenceBase)
	iosSource := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{` + body + `})())`
	got := iosFSPromisesRuntime(t, iosSource)
	if got != want {
		t.Fatalf("Node 22 fs/promises operations mismatch: Node=%s iPhone=%s", want, got)
	}
}

func TestIOSNPMFSPromisesEncodingMatrix(t *testing.T) {
	source := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{
const p=require('node:fs/promises');
const path=require('node:path');
const base='/data/fs-promises-encodings';
await p.mkdir(base,{recursive:true});
const text=path.join(base,'utf8.bin');
await p.writeFile(text,'A漢🐟');
const bytes=await p.readFile(text);
const latin1=await p.readFile(text,'latin1');
const binary=await p.readFile(text,'binary');
const ascii=await p.readFile(text,'ascii');
const encoded=path.join(base,'encoded.bin');
await p.writeFile(encoded,'4142',{encoding:'hex'});
await p.appendFile(encoded,'SGk=',{encoding:'base64'});
const utf16=path.join(base,'utf16.bin');
await p.writeFile(utf16,'A漢',{encoding:'utf-16le'});
const ucs2=path.join(base,'ucs2.bin');
await p.writeFile(ucs2,'B漢','ucs2');
const arrayBuffer=path.join(base,'arraybuffer.bin');
await p.writeFile(arrayBuffer,new Uint8Array([7,8,9]).buffer);
const view=path.join(base,'dataview.bin');
const viewBuffer=new Uint8Array([4,5,6]).buffer;
await p.writeFile(view,new DataView(viewBuffer,1,1));
return {
  utf8:await p.readFile(text,'UTF-8'),hex:await p.readFile(text,'hex'),defaultHex:bytes.toString('hex'),
  base64:await p.readFile(text,'base64'),base64url:await p.readFile(text,'base64url'),
  latin1Codes:Array.from(latin1,value=>value.codePointAt(0)),
  binaryCodes:Array.from(binary,value=>value.codePointAt(0)),
  asciiCodes:Array.from(ascii,value=>value.codePointAt(0)),
  utf16:await p.readFile(utf16,{encoding:'utf-16le'}),ucs2:await p.readFile(ucs2,'ucs2'),
  writeEncodingHex:await p.readFile(encoded,'hex'),arrayBufferHex:await p.readFile(arrayBuffer,'hex'),
  dataViewHex:await p.readFile(view,'hex')
}})())`
	got := iosFSPromisesRuntime(t, source)
	want := `{"utf8":"A漢🐟","hex":"41e6bca2f09f909f","defaultHex":"41e6bca2f09f909f","base64":"Qea8ovCfkJ8=","base64url":"Qea8ovCfkJ8","latin1Codes":[65,230,188,162,240,159,144,159],"binaryCodes":[65,230,188,162,240,159,144,159],"asciiCodes":[65,102,60,34,112,31,16,31],"utf16":"A漢","ucs2":"B漢","writeEncodingHex":"41424869","arrayBufferHex":"070809","dataViewHex":"05"}`
	if got != want {
		t.Fatalf("fs/promises encoding matrix mismatch: want=%s got=%s", want, got)
	}
}

func TestIOSNPMFSPromisesErrorsAndSandbox(t *testing.T) {
	source := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{
const fs=require('node:fs');
const p=require('node:fs/promises');
const path=require('node:path');
const base='/data/fs-promises-errors';
const dir=path.join(base,'nested');
const file=path.join(dir,'file.txt');
const sealed='/package/package.json';
await p.mkdir(dir,{recursive:true});
await p.writeFile(file,'x');
const code=async operation=>{try{await operation();return 'ok'}catch(error){return error.code||error.name||'unknown'}};
const missing=path.join(base,'missing');
const missingParent=path.join(base,'absent','child');
const result={
  missingRead:await code(()=>p.readFile(missing)),missingAccess:await code(()=>p.access(missing)),
  missingStat:await code(()=>p.stat(missing)),
  missingLstat:(await p.lstat(missing,{throwIfNoEntry:false}))===undefined?'undefined':'present',
  missingRm:await code(()=>p.rm(missing)),missingRmForce:await code(()=>p.rm(missing,{force:true})),
  missingParentWrite:await code(()=>p.writeFile(missingParent,'x')),
  readDirectory:await code(()=>p.readFile(dir)),readFileAsDirectory:await code(()=>p.readdir(file)),
  unlinkDirectory:await code(()=>p.unlink(dir)),mkdirExisting:await code(()=>p.mkdir(base)),
  mkdirMissingParent:await code(()=>p.mkdir(missingParent)),mkdirExistingRecursive:await code(()=>p.mkdir(base,{recursive:true})),
  writeExclusiveExisting:await code(()=>p.writeFile(file,'x',{flag:'wx'})),
  invalidReadEncoding:await code(()=>p.readFile(file,'not-an-encoding')),
  invalidWriteEncoding:await code(()=>p.writeFile(file,'x',{encoding:'not-an-encoding'})),
  invalidWriteFlag:await code(()=>p.writeFile(file,'x',{flag:'r+'})),
  invalidWriteData:await code(()=>p.writeFile(file,{not:'bytes'})),
  nonRecursiveRm:await code(()=>p.rm(dir)),nonRecursiveRmdir:await code(()=>p.rmdir(dir)),
  traversal:await code(()=>p.stat('/data/../package/package.json')),
  relativeTraversal:await code(()=>p.stat('../outside')),
  outsideRoot:await code(()=>p.stat('/outside/file')),
  colonPath:await code(()=>p.stat('/data/bad:name')),
  backslashPath:await code(()=>p.stat('/data/bad\\name')),
  nulPath:await code(()=>p.stat('/data/bad\u0000name')),
  tooDeepPath:await code(()=>p.stat('/data/a/b/c/d/e/f/g/h/i')),
  longPathComponent:await code(()=>p.stat('/data/'+('x'.repeat(129)))),
  sealedRead:await p.readFile(sealed,'utf8'),
  sealedReadAccess:await code(()=>p.access(sealed,fs.constants.R_OK)),
  sealedWriteAccess:await code(()=>p.access(sealed,fs.constants.W_OK)),
  sealedWrite:await code(()=>p.writeFile(sealed,'changed')),
  sealedAppend:await code(()=>p.appendFile(sealed,'changed')),
  sealedMkdir:await code(()=>p.mkdir('/package/new-directory')),
  sealedUnlink:await code(()=>p.unlink(sealed)),sealedRm:await code(()=>p.rm(sealed,{force:true})),
  sealedRmdir:await code(()=>p.rmdir(sealed)),
  sealedRename:await code(()=>p.rename(sealed,path.join(base,'renamed'))),
  sealedCopyDestination:await code(()=>p.copyFile(file,sealed)),
  sealedCopySource:await code(()=>p.copyFile(sealed,path.join(base,'copied-from-package'))),
  packageRootListsFixture:(await p.readdir('/package')).includes('package.json')
};
result.copiedPackageText=await p.readFile(path.join(base,'copied-from-package'),'utf8');
return result;
})())`
	manifest := `{"name":"fixture","main":"bundle.js","exports":{"./server":"./bundle.js"}}`
	got := iosFSPromisesRuntime(t, source)
	var actual map[string]any
	if err := json.Unmarshal([]byte(got), &actual); err != nil {
		t.Fatalf("decode fs/promises sandbox matrix %q: %v", got, err)
	}
	want := map[string]any{
		"missingRead": "ENOENT", "missingAccess": "ENOENT", "missingStat": "ENOENT", "missingLstat": "undefined",
		"missingRm": "ENOENT", "missingRmForce": "ok", "missingParentWrite": "ENOENT",
		"readDirectory": "EISDIR", "readFileAsDirectory": "ENOTDIR", "unlinkDirectory": "EISDIR",
		"mkdirExisting": "EEXIST", "mkdirMissingParent": "ENOENT", "mkdirExistingRecursive": "ok",
		"writeExclusiveExisting": "EEXIST", "invalidReadEncoding": "EINVAL", "invalidWriteEncoding": "EINVAL",
		"invalidWriteFlag": "EINVAL", "invalidWriteData": "EINVAL", "nonRecursiveRm": "ENOTEMPTY", "nonRecursiveRmdir": "ENOTEMPTY",
		"traversal": "EACCES", "relativeTraversal": "EACCES", "outsideRoot": "EACCES", "colonPath": "EACCES",
		"backslashPath": "EACCES", "nulPath": "EACCES", "tooDeepPath": "EACCES", "longPathComponent": "EACCES",
		"sealedRead": manifest, "sealedReadAccess": "ok", "sealedWriteAccess": "EROFS", "sealedWrite": "EROFS",
		"sealedAppend": "EROFS", "sealedMkdir": "EROFS", "sealedUnlink": "EROFS", "sealedRm": "EROFS",
		"sealedRmdir": "EROFS", "sealedRename": "EROFS", "sealedCopyDestination": "EROFS",
		"sealedCopySource": "ok", "copiedPackageText": manifest, "packageRootListsFixture": true,
	}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("iPhone fs/promises sandbox/error contract mismatch: want=%v got=%v", want, actual)
	}
}

func TestIOSNPMFSPromisesQuota(t *testing.T) {
	source := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{
const p=require('node:fs/promises');
const path=require('node:path');
const base='/data/fs-promises-quota';
await p.mkdir(base,{recursive:true});
const max=path.join(base,'max.bin');
await p.writeFile(max,'x'.repeat(1<<20));
const size=(await p.stat(max)).size;
const code=async operation=>{try{await operation();return 'ok'}catch(error){return error.code||error.name||'unknown'}};
const appendBeyond=await code(()=>p.appendFile(max,'y'));
for(let i=0;i<30;i++) await p.writeFile(path.join(base,'entry-'+i),'');
const overflow=await code(()=>p.writeFile(path.join(base,'overflow'),''));
return {maxSize:size,appendBeyond,entryCount:(await p.readdir(base)).length,overflow};
})())`
	got := iosFSPromisesRuntime(t, source)
	want := `{"maxSize":1048576,"appendBeyond":"EFBIG","entryCount":31,"overflow":"ENOSPC"}`
	if got != want {
		t.Fatalf("fs/promises iOS quota contract mismatch: want=%s got=%s", want, got)
	}
}

func TestIOSNPMFSPromisesConcurrentAtomicUpdates(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	root := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	const atomicPath = "/data/fs-promises-concurrent/atomic.txt"
	const appendPath = "/data/fs-promises-concurrent/append.txt"
	setup := iosFSPromisesLoad(t, ctx, root, `module.exports.onRequest=async()=>{
const p=require('node:fs/promises');
await p.mkdir('/data/fs-promises-concurrent',{recursive:true});
await p.writeFile('/data/fs-promises-concurrent/atomic.txt','initial');
await p.writeFile('/data/fs-promises-concurrent/append.txt','seed|');
return JSON.stringify(true);
}`)
	var setupResult struct {
		Body string `json:"body"`
	}
	if err := setup.call(ctx, "onRequest", map[string]any{}, &setupResult); err != nil || setupResult.Body != "true" {
		t.Fatalf("initialize concurrent fs/promises fixture: %v, body=%q", err, setupResult.Body)
	}

	updates := []struct{ write, append string }{
		{"red:" + strings.Repeat("r", 16<<10), "<0>"},
		{"green:" + strings.Repeat("g", 16<<10), "<1>"},
		{"blue:" + strings.Repeat("b", 16<<10), "<2>"},
	}
	appenders := make([]string, 0, len(updates))
	writes := make([]string, 0, len(updates))
	vms := make([]*mobileVM, 0, len(updates))
	for _, update := range updates {
		writeJSON, err := json.Marshal(update.write)
		if err != nil {
			t.Fatal(err)
		}
		appendJSON, err := json.Marshal(update.append)
		if err != nil {
			t.Fatal(err)
		}
		writes = append(writes, update.write)
		appenders = append(appenders, update.append)
		source := `module.exports.onRequest=async()=>{const p=require('node:fs/promises');for(let i=0;i<8;i++)await p.writeFile(` + string(iosFSPromisesMustJSON(t, atomicPath)) + `,` + string(writeJSON) + `);await p.appendFile(` + string(iosFSPromisesMustJSON(t, appendPath)) + `,` + string(appendJSON) + `);return JSON.stringify(true)}`
		vms = append(vms, iosFSPromisesLoad(t, ctx, root, source))
	}
	allowedJSON, err := json.Marshal(writes)
	if err != nil {
		t.Fatal(err)
	}
	readerSource := `module.exports.onRequest=async()=>{const p=require('node:fs/promises'),allowed=new Set(['initial',...` + string(allowedJSON) + `]);let invalid=false;for(let i=0;i<24;i++){if(!allowed.has(await p.readFile(` + string(iosFSPromisesMustJSON(t, atomicPath)) + `,'utf8')))invalid=true;await new Promise(resolve=>setTimeout(resolve,0))}return JSON.stringify({invalid,reads:24})}`
	reader := iosFSPromisesLoad(t, ctx, root, readerSource)
	failures := make(chan error, len(vms)+1)
	start := make(chan struct{})
	var wait sync.WaitGroup
	call := func(vm *mobileVM) {
		defer wait.Done()
		<-start
		var response struct {
			Body string `json:"body"`
		}
		if err := vm.call(ctx, "onRequest", map[string]any{}, &response); err != nil {
			failures <- err
		} else if response.Body != "true" {
			failures <- errors.New("concurrent fs/promises writer did not return a true body")
		}
	}
	for _, vm := range vms {
		wait.Add(1)
		go call(vm)
	}
	var observations struct {
		Invalid bool `json:"invalid"`
		Reads   int  `json:"reads"`
	}
	wait.Add(1)
	go func() {
		defer wait.Done()
		<-start
		var response struct {
			Body string `json:"body"`
		}
		if err := reader.call(ctx, "onRequest", map[string]any{}, &response); err != nil {
			failures <- err
			return
		}
		if err := json.Unmarshal([]byte(response.Body), &observations); err != nil {
			failures <- err
		}
	}()
	close(start)
	wait.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	if observations.Invalid || observations.Reads != 24 {
		t.Fatalf("concurrent read observed a partial replacement or wrong read count: %+v", observations)
	}

	finalReader := iosFSPromisesLoad(t, ctx, root, `module.exports.onRequest=async()=>JSON.stringify({
  write:await require('node:fs/promises').readFile('/data/fs-promises-concurrent/atomic.txt','utf8'),
  appended:await require('node:fs/promises').readFile('/data/fs-promises-concurrent/append.txt','utf8')
})`)
	var response struct {
		Body string `json:"body"`
	}
	if err := finalReader.call(ctx, "onRequest", map[string]any{}, &response); err != nil {
		t.Fatalf("final concurrent fs/promises read: %v", err)
	}
	var final struct {
		Write    string `json:"write"`
		Appended string `json:"appended"`
	}
	if err := json.Unmarshal([]byte(response.Body), &final); err != nil {
		t.Fatalf("decode final concurrent fs/promises body %q: %v", response.Body, err)
	}
	if !slices.Contains(writes, final.Write) {
		t.Fatalf("atomic replacement exposed a torn or unknown payload of %d bytes", len(final.Write))
	}
	if !strings.HasPrefix(final.Appended, "seed|") {
		t.Fatalf("concurrent append changed the existing prefix: %q", final.Appended)
	}
	for _, value := range appenders {
		if count := strings.Count(final.Appended, value); count != 1 {
			t.Fatalf("concurrent append token %q occurred %d times in %q", value, count, final.Appended)
		}
	}
	if len(final.Appended) != len("seed|")+len(strings.Join(appenders, "")) {
		t.Fatalf("concurrent append exposed partial or extra bytes: %q", final.Appended)
	}
}

func iosFSPromisesMustJSON(t *testing.T, value string) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}
