package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const iosUtimesNodeFixtureFile = "fs-utimes-node22.cjs"

func iosUtimesLoad(t *testing.T, ctx context.Context, root, source string) *mobileVM {
	t.Helper()
	entry := filepath.Join(root, "bundle.js")
	vm, err := mobileLoadScoped(ctx, source, entry, root)
	if err != nil {
		t.Fatalf("load utimes fixture: %v", err)
	}
	return vm
}

func iosUtimesNativeTimes(t *testing.T, bundle, name string) (float64, float64) {
	t.Helper()
	root, err := mobileDataRoot(filepath.Join(bundle, "bundle.js"))
	if err != nil {
		t.Fatalf("open plugin data root: %v", err)
	}
	defer root.Close()
	info, err := root.Stat(name)
	if err != nil {
		t.Fatalf("stat plugin data file %s: %v", name, err)
	}
	value := reflect.Indirect(reflect.ValueOf(info.Sys()))
	var atime reflect.Value
	for _, field := range []string{"Atim", "Atimespec"} {
		atime = value.FieldByName(field)
		if atime.IsValid() {
			break
		}
	}
	if !atime.IsValid() {
		t.Fatalf("filesystem stat does not expose an access timestamp: %T", info.Sys())
	}
	seconds := atime.FieldByName("Sec")
	nanoseconds := atime.FieldByName("Nsec")
	if !seconds.IsValid() || !nanoseconds.IsValid() {
		t.Fatalf("filesystem access timestamp shape unsupported: %v", atime.Type())
	}
	readInteger := func(value reflect.Value) int64 {
		if value.Kind() >= reflect.Uint && value.Kind() <= reflect.Uint64 {
			return int64(value.Uint())
		}
		return value.Int()
	}
	atimeMs := float64(readInteger(seconds))*1000 + float64(readInteger(nanoseconds))/1e6
	return atimeMs, float64(info.ModTime().Unix())*1000 + float64(info.ModTime().Nanosecond())/1e6
}

func TestIOSNode22FSUtimesDifferential(t *testing.T) {
	body := `const fs=require('node:fs');
const p=require('node:fs/promises');
const path=require('node:path');
const base=process.argv[2]||'/data/fs-utimes';
const syncFile=path.join(base,'sync.bin');
const asyncFile=path.join(base,'async.bin');
const negativeFile=path.join(base,'negative.bin');
const callbackFile=path.join(base,'callback.bin');
const dir=path.join(base,'directory');
const code=operation=>{try{operation();return 'ok'}catch(error){return error.code||error.name}};
const asyncCode=async operation=>{try{await operation();return 'ok'}catch(error){return error.code||error.name}};
await p.mkdir(base,{recursive:true});
await p.mkdir(dir);
fs.writeFileSync(syncFile,'sync');
fs.writeFileSync(asyncFile,'async');
fs.writeFileSync(negativeFile,'negative');
fs.writeFileSync(callbackFile,'callback');
fs.utimesSync(negativeFile,0,0);
const syncReturn=fs.utimesSync(Buffer.from(syncFile),new Date(1700000000001),1700000000.123);
const syncStat=fs.statSync(syncFile);
const negativeBefore=Date.now();
fs.utimesSync(negativeFile,-1,0);
const negativeAtime=fs.statSync(negativeFile).atimeMs;
const negativeAtimeRecent=negativeAtime>=negativeBefore-1000&&negativeAtime<=Date.now()+1000;
const pending=p.utimes(Buffer.from(asyncFile),1700000000.125,new Date(1700000000456));
const promiseReturn=pending instanceof Promise;
const asyncReturn=await pending;
const asyncStat=fs.statSync(asyncFile);
const callbackReturn=await new Promise((resolve,reject)=>{
  const returned=fs.utimes(callbackFile,new Date(1700000000789),1700000000.987,error=>error?reject(error):resolve(undefined));
  if(returned!==undefined) reject(Error('callback API returned a value'));
});
const callbackStat=fs.statSync(callbackFile);
const callbackError=await new Promise(resolve=>fs.utimes(path.join(base,'missing'),1,2,error=>resolve(error?.code||'ok')));
fs.utimesSync(dir,new Date(1700000000789),new Date(1700000000987));
const directoryStat=fs.statSync(dir);
return {
  methods:typeof fs.utimes==='function'&&typeof fs.utimesSync==='function'&&typeof p.utimes==='function',
  syncReturn:syncReturn===undefined,
  promiseReturn,
  asyncReturn:asyncReturn===undefined,
  callbackReturn:callbackReturn===undefined,
  callbackError,
  callbackAtime:callbackStat.atimeMs??null,
  callbackMtime:callbackStat.mtimeMs,
  callbackWithoutFunction:code(()=>fs.utimes(syncFile,1,2,null)),
  syncAtime:syncStat.atimeMs??null,
  syncMtime:syncStat.mtimeMs,
  asyncAtime:asyncStat.atimeMs??null,
  asyncMtime:asyncStat.mtimeMs,
  directoryMtime:directoryStat.mtimeMs,
  negativeAtimeRecent,
  invalidSync:code(()=>fs.utimesSync(syncFile,NaN,1)),
  invalidAsync:await asyncCode(()=>p.utimes(asyncFile,1,true)),
  missing:await asyncCode(()=>p.utimes(path.join(base,'missing'),1,2))
};`
	reference := t.TempDir()
	referenceBase := filepath.Join(reference, "runtime")
	nodeSource := `(async()=>{` + body + `})().then(value=>process.stdout.write(JSON.stringify(value))).catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	if err := os.WriteFile(filepath.Join(reference, iosUtimesNodeFixtureFile), []byte(nodeSource), 0600); err != nil {
		t.Fatal(err)
	}
	want := iosNode22Strict(t, reference, iosUtimesNodeFixtureFile, referenceBase)
	bundle := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	source := `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{` + body + `})())`
	vm := iosUtimesLoad(t, ctx, bundle, source)
	var response struct {
		Body string `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &response); err != nil {
		t.Fatalf("run utimes fixture: %v", err)
	}
	var actual map[string]any
	if err := json.Unmarshal([]byte(response.Body), &actual); err != nil {
		t.Fatalf("decode iOS utimes result %q: %v", response.Body, err)
	}
	var expected map[string]any
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatalf("decode Node 22 reference %q: %v", want, err)
	}
	actual["syncAtime"], _ = iosUtimesNativeTimes(t, bundle, "fs-utimes/sync.bin")
	actual["asyncAtime"], _ = iosUtimesNativeTimes(t, bundle, "fs-utimes/async.bin")
	actual["callbackAtime"], _ = iosUtimesNativeTimes(t, bundle, "fs-utimes/callback.bin")
	negativeAtime, _ := iosUtimesNativeTimes(t, bundle, "fs-utimes/negative.bin")
	actual["negativeAtimeRecent"] = negativeAtime >= float64(time.Now().Add(-5*time.Second).UnixMilli())
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("Node 22 fs.utimes mismatch: Node=%v iPhone=%v", expected, actual)
	}
}

func TestIOSNPMFSUtimesErrorsAndSandbox(t *testing.T) {
	const source = `module.exports.onRequest=async()=>JSON.stringify(await (async()=>{
const fs=require('node:fs');
const p=require('node:fs/promises');
const file='/data/fs-utimes-errors/file';
await p.mkdir('/data/fs-utimes-errors',{recursive:true});
fs.writeFileSync(file,'x');
const asyncCode=async operation=>{try{await operation();return 'ok'}catch(error){return error.code||error.name}};
return {
  invalidPathAndTime:(()=>{try{fs.utimesSync('/outside/file',NaN,1);return 'ok'}catch(error){return error.code||error.name}})(),
  invalidPathType:(()=>{try{fs.utimesSync(3,NaN,1);return 'ok'}catch(error){return error.code||error.name}})(),
  invalidString:(()=>{try{fs.utimesSync(file,'not-a-number',1);return 'ok'}catch(error){return error.code||error.name}})(),
  invalidAsync:await asyncCode(()=>p.utimes(file,1,{})),
  invalidAsyncPathType:await asyncCode(()=>p.utimes(3,NaN,1)),
  missing:await asyncCode(()=>p.utimes('/data/fs-utimes-errors/missing',1,2)),
  package:await asyncCode(()=>p.utimes('/package/package.json',1,2)),
  traversal:await asyncCode(()=>p.utimes('/data/../../outside',1,2)),
  outside:await asyncCode(()=>p.utimes('/outside/file',1,2))
}})())`
	got := iosUtimesRuntime(t, source)
	want := `{"invalidPathAndTime":"ERR_INVALID_ARG_TYPE","invalidPathType":"ERR_INVALID_ARG_TYPE","invalidString":"ERR_INVALID_ARG_TYPE","invalidAsync":"ERR_INVALID_ARG_TYPE","invalidAsyncPathType":"ERR_INVALID_ARG_TYPE","missing":"ENOENT","package":"EROFS","traversal":"EACCES","outside":"EACCES"}`
	if got != want {
		t.Fatalf("iOS fs.utimes error/sandbox mismatch: want=%s got=%s", want, got)
	}
}

func iosUtimesRuntime(t *testing.T, source string) string {
	t.Helper()
	root := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	vm := iosUtimesLoad(t, ctx, root, source)
	var result struct {
		Body string `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
		t.Fatalf("run utimes error fixture: %v", err)
	}
	return result.Body
}

func TestIOSNPMFSUtimesDatePrecision(t *testing.T) {
	atimeMs, mtimeMs := iosUtimesRuntimeTimes(t)
	if atimeMs != 1700000000000.999 || mtimeMs != 1700000000122.999 {
		t.Fatalf("utimes Date precision mismatch: atimeMs=%v mtimeMs=%v", atimeMs, mtimeMs)
	}
}

func iosUtimesRuntimeTimes(t *testing.T) (float64, float64) {
	t.Helper()
	root := mobileProviderFixture(t, `export default function Plugin() { return {} }`)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	source := `module.exports.onRequest=async()=>{const p=require('node:fs/promises');await p.mkdir('/data/fs-utimes-precision',{recursive:true});await p.writeFile('/data/fs-utimes-precision/file','x');await p.utimes('/data/fs-utimes-precision/file',new Date(1700000000001),new Date(1700000000123));return 'ok'}`
	vm := iosUtimesLoad(t, ctx, root, source)
	var result struct {
		Body string `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
		t.Fatalf("run utimes precision fixture: %v", err)
	}
	if result.Body != "ok" {
		t.Fatalf("unexpected utimes result: %s", result.Body)
	}
	return iosUtimesNativeTimes(t, root, "fs-utimes-precision/file")
}
