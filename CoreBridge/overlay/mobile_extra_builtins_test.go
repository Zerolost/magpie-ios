package plugin

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func iosExtraBuiltinsNode22(t *testing.T, source string) string {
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
	output, err := exec.CommandContext(ctx, binary, "-e", source).CombinedOutput()
	if err != nil {
		t.Fatalf("Node 22 reference failed: %v: %s", err, output)
	}
	return string(output)
}

func iosExtraBuiltinsMain(t *testing.T, body string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	source := `module.exports.onRequest=()=>JSON.stringify((function(){` + body + `})())`
	vm, err := mobileLoad(ctx, source, "")
	if err != nil {
		t.Fatalf("load main runtime: %v", err)
	}
	var result struct {
		Body string `json:"body"`
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil {
		t.Fatalf("call main runtime: %v", err)
	}
	return result.Body
}

func iosExtraBuiltinsWorker(t *testing.T, body string) string {
	t.Helper()
	root, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	name := "extra-builtins.cjs"
	iosWorkerFile(t, root, name, `process.stdout.write(JSON.stringify((function(){`+body+`})()))`)
	raw, err := vm.startWorker("run", `["`+name+`"]`)
	if err != nil {
		t.Fatalf("run worker: %v: %s", err, raw)
	}
	var result iosWorkerResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatalf("decode worker result: %v: %q", err, raw)
	}
	return result.Stdout
}

func TestIOSNode22ExtraBuiltinsDifferential(t *testing.T) {
	cases := map[string]string{
		"async-hooks-explicit-scope": `const {AsyncLocalStorage,AsyncResource,createHook,executionAsyncId,executionAsyncResource,triggerAsyncId}=require('node:async_hooks')
const storage=new AsyncLocalStorage()
const run=storage.run('outer',function(value){return [storage.getStore(),value]},7)
const restored=storage.getStore()===undefined
let caught=false
try{storage.run('throwing',()=>{throw new Error('scope failure')})}catch{caught=true}
const restoredAfterThrow=storage.getStore()===undefined
const resource=storage.run('resource-store',()=>new AsyncResource('fixture',{triggerAsyncId:0}))
const scoped=resource.runInAsyncScope(function(value){return [storage.getStore(),this.tag,executionAsyncId()===resource.asyncId(),triggerAsyncId(),executionAsyncResource()===resource,value]},{tag:'receiver'},9)
const resourceBound=resource.bind(()=>storage.getStore())()
const bound=storage.run('bound-store',()=>AsyncLocalStorage.bind(()=>storage.getStore()))()
const snapshot=storage.run('snapshot-store',()=>AsyncLocalStorage.snapshot())
const snapshotValue=snapshot(()=>storage.getStore())
storage.enterWith('entered-store')
const exited=storage.exit(()=>storage.getStore())
const restoredAfterExit=storage.getStore()
storage.disable()
const disabled=storage.getStore()===undefined
const events=[]
const hook=createHook({init(id,type,trigger){events.push(['init',type,trigger>0||trigger===0])},before(){events.push(['before'])},after(){events.push(['after'])}})
const enableReturnsSelf=hook.enable()===hook
const enabledState=hook.enabled===true
const hooked=new AsyncResource('hook-fixture',{triggerAsyncId:0})
hooked.runInAsyncScope(()=>true)
const disableReturnsSelf=hook.disable()===hook
const disabledState=hook.enabled===false
hooked.emitDestroy()
return {run,restored,caught,restoredAfterThrow,scoped,resourceTrigger:resource.triggerAsyncId(),resourceBound,bound,snapshotValue,exited,restoredAfterExit,disabled,events,enabledState,disabledState,enableReturnsSelf,disableReturnsSelf,destroyReturnsSelf:resource.emitDestroy()===resource}`,
		"module-and-string-decoder": `const mod=require('node:module')
const local=mod.createRequire(new URL('file:///package/src/entry.cjs'))
const decoder=require('node:string_decoder')
const utf8=new decoder.StringDecoder('utf8')
const utf8Output=[utf8.write(Buffer.from([0x61,0xe6])),utf8.write(Buffer.from([0xb1,0x89,0xf0])),utf8.end(Buffer.from([0x9f,0x90,0x9f]))]
const utf16=new decoder.StringDecoder('utf16le')
const utf16Bytes=Buffer.from([0x41,0x00,0x3d,0xd8,0x9f,0xdc])
const utf16Output=[utf16.write(utf16Bytes.subarray(0,3)),utf16.write(utf16Bytes.subarray(3,5)),utf16.end(utf16Bytes.subarray(5))]
const base64=new decoder.StringDecoder('base64')
const base64Output=[base64.write(Buffer.from('a')),base64.write(Buffer.from('b')),base64.end(Buffer.from('c'))]
const hex=new decoder.StringDecoder('hex')
const hexOutput=[hex.write(Buffer.from([0x61])),hex.end(Buffer.from([0x62]))]
let invalidEncoding=false
try{new decoder.StringDecoder('not-an-encoding')}catch(error){invalidEncoding=error instanceof TypeError}
return {moduleIdentity:local('module')===mod,requireIdentity:local('node:async_hooks')===require('async_hooks'),moduleSelf:mod.Module===mod,builtins:['async_hooks','module','string_decoder'].every(name=>mod.builtinModules.includes(name)&&mod.isBuiltin(name)&&mod.isBuiltin('node:'+name)),noNodePrefix:!mod.builtinModules.includes('node:async_hooks'),rejectNearMiss:!mod.isBuiltin('node:node:async_hooks')&&!mod.isBuiltin('string_decoder/extra'),resolve:local.resolve('node:async_hooks'),decoderIdentity:decoder===local('string_decoder'),decoderClass:typeof decoder.StringDecoder==='function',utf8Output,utf16Output,base64Output,hexOutput,invalidEncoding}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			referenceSource := `process.stdout.write(JSON.stringify((function(){` + body + `})()))`
			want := iosExtraBuiltinsNode22(t, referenceSource)
			if got := iosExtraBuiltinsMain(t, body); got != want {
				t.Fatalf("Node 22 main-runtime mismatch: Node=%s iPhone=%s", want, got)
			}
			if got := iosExtraBuiltinsWorker(t, body); got != want {
				t.Fatalf("Node 22 worker-runtime mismatch: Node=%s iPhone=%s", want, got)
			}
		})
	}
}

func TestIOSNode22UtilityOptionsAndDomains(t *testing.T) {
	body := `const {parseArgs,stripVTControlCharacters}=require('node:util')
const url=require('url')
const result=parseArgs({options:{verbose:{type:'boolean',short:'v'},name:{type:'string',short:'n'},x:{type:'string',multiple:true},fallback:{type:'boolean',default:true}},args:['-vvnhi','--x=yo','--no-verbose','--x','next','--','-a'],allowNegative:true,allowPositionals:true,tokens:true})
const errors=[['--unknown'],['-n'],['a']].map(args=>{try{parseArgs({args,options:{name:{type:'string',short:'n'}}})}catch(error){return error.code}})
const ascii=url.domainToASCII('例子.测试')
return {result,errors,plain:stripVTControlCharacters('\u001b[31mred\u001b[0m'),ascii,unicode:url.domainToUnicode(ascii)}`
	want := iosExtraBuiltinsNode22(t, `process.stdout.write(JSON.stringify((function(){`+body+`})()))`)
	for _, got := range []string{iosExtraBuiltinsMain(t, body), iosExtraBuiltinsWorker(t, body)} {
		if got != want {
			t.Fatalf("options and domains: %s vs %s", got, want)
		}
	}
}
