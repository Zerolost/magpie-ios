package plugin

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

const iosProcessNextTickProbe = `
const proc = require('node:process')
const order = []
const tickReturn = proc.nextTick((left, right) => {
  order.push('tick:' + left + ':' + right)
  proc.nextTick(() => order.push('nested-tick'))
}, 'alpha', 7)
proc.nextTick(() => order.push('second-tick'))
Promise.resolve().then(() => {
  order.push('promise')
  proc.nextTick(() => order.push('tick-from-promise'))
  Promise.resolve().then(() => order.push('nested-promise'))
})
await new Promise(resolve => setTimeout(resolve, 0))
const caught = fn => {
  try { fn(); return {name:null, code:null} }
  catch (error) { return {name:error.name, code:error.code ?? null} }
}
const invalidNextTick = caught(() => proc.nextTick(null))
const initialExitCode = proc.exitCode
proc.exitCode = 7
const numberExitCode = proc.exitCode
proc.exitCode = '12'
const stringExitCode = proc.exitCode
const invalidExitCodeType = caught(() => { proc.exitCode = 'still-not-a-number' })
proc.exitCode = undefined
const clearedUndefinedExitCode = proc.exitCode
proc.exitCode = 5
const invalidExitCode = caught(() => { proc.exitCode = 1.5 })
const preservedExitCode = proc.exitCode
proc.exitCode = null
const clearedExitCode = proc.exitCode
const descriptor = Object.getOwnPropertyDescriptor(proc, 'exitCode')
return {
  aliases:proc === require('process'),
  tickReturnType:typeof tickReturn,
  order,
  invalidNextTick,
  initialExitCode,
  numberExitCode,
  stringExitCode,
  invalidExitCodeType,
  clearedUndefinedExitCode,
  invalidExitCode,
  preservedExitCode,
  clearedExitCode,
  descriptor:{get:typeof descriptor.get, set:typeof descriptor.set, enumerable:descriptor.enumerable, configurable:descriptor.configurable}
}
`

func TestIOSNode22ProcessNextTickExitCodeDifferential(t *testing.T) {
	probe := `const result=await (async()=>{` + iosProcessNextTickProbe + `})();`
	nodeSource := `(async()=>{` + probe + `process.stdout.write(JSON.stringify(result))})().catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})`
	want := iosNode22(t, t.TempDir(), "-e", nodeSource)
	versionCheck := `const proc=require('node:process');if(proc.version!==undefined||proc.versions!==undefined||Object.prototype.hasOwnProperty.call(proc,'version')||Object.prototype.hasOwnProperty.call(proc,'versions')||!Object.isFrozen(proc)||Object.keys(proc.env).length!==0||!Object.isFrozen(proc.env))throw Error('mobile sandbox runtime metadata/env contract mismatch');`
	mobileProbe := probe + versionCheck
	t.Run("main", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		mainSource := `module.exports.onRequest=async()=>{` + mobileProbe + `return JSON.stringify(result)}`
		vm, err := mobileLoad(ctx, mainSource, "")
		if err != nil {
			t.Fatal(err)
		}
		var mainResult struct{ Body string }
		if err := vm.call(ctx, "onRequest", map[string]any{}, &mainResult); err != nil {
			t.Fatalf("main process probe failed: %v", err)
		}
		if mainResult.Body != want {
			t.Fatalf("Node 22 main process mismatch: Node=%s iPhone=%s", want, mainResult.Body)
		}
	})
	t.Run("worker", func(t *testing.T) {
		root, _ := iosWorkerFixture(t, `const output=execFileSync('node',['./process-nexttick.mjs'],{encoding:'utf8'});return {output}`)
		workerSource := `(async()=>{` + mobileProbe + `process.stdout.write(JSON.stringify(result))})().catch(error=>process.stdout.write(JSON.stringify({workerError:String(error),name:error?.name,code:error?.code,stack:error?.stack})))`
		iosWorkerFile(t, root, "process-nexttick.mjs", workerSource)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		answer, err := mobileRunTool(ctx, root, "run", json.RawMessage(`{}`), "test")
		if err != nil {
			t.Fatalf("worker process probe failed: %v", err)
		}
		if answer.Text != want {
			t.Fatalf("Node 22 worker process mismatch: Node=%s Worker=%s", want, answer.Text)
		}
	})
	t.Run("worker-tick-only", func(t *testing.T) {
		workerProbe := `const proc=require('node:process');const order=[];proc.exitCode=7;proc.nextTick(()=>{order.push('tick');process.stdout.write(JSON.stringify({order,exit:proc.exitCode}));proc.exitCode=null})`
		workerWant := iosNode22(t, t.TempDir(), "-e", workerProbe)
		root, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
		iosWorkerFile(t, root, "process-nexttick.mjs", workerProbe)
		raw, err := vm.startWorker("run", `["process-nexttick.mjs"]`)
		if err != nil {
			t.Fatalf("worker process probe start failed: %v", err)
		}
		var result iosWorkerResult
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatalf("worker process probe result invalid: %v; raw=%s", err, raw)
		}
		if result.Stderr != "" {
			t.Fatalf("worker process probe stderr: %s", result.Stderr)
		}
		if result.Stdout != workerWant {
			t.Fatalf("worker process mismatch: Node=%s Worker=%s", workerWant, result.Stdout)
		}
	})
}

func TestIOSProcessNextTickCallbackExceptionIsolation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	vm, err := mobileLoad(ctx, `let first=true;module.exports.onRequest=async()=>{if(first){first=false;process.nextTick(()=>{throw new Error('process.nextTick callback failure')});await new Promise(resolve=>setTimeout(resolve,0));return false}return true}`, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := vm.call(ctx, "onRequest", map[string]any{}, nil); err == nil || ctx.Err() != nil {
		t.Fatalf("expected nextTick callback failure, got %v, context %v", err, ctx.Err())
	}
	var result struct{ Body bool }
	if err := vm.call(ctx, "onRequest", map[string]any{}, &result); err != nil || !result.Body {
		t.Fatalf("nextTick callback failure leaked into next call: %+v, %v", result, err)
	}
}

func TestIOSProcessNextTickWorkerCallbackException(t *testing.T) {
	const source = `(async()=>{
  process.nextTick(()=>{
    if (process.argv[2] === 'throw') throw new Error('process.nextTick callback failure')
    process.stdout.write('tick')
  })
  await new Promise(resolve=>setTimeout(resolve,0))
  process.stdout.write(':timer')
})()`
	for _, mode := range []string{"control", "throw"} {
		t.Run(mode, func(t *testing.T) {
			root, _ := iosWorkerFixture(t, `return {output:execFileSync('node',['./process-nexttick-failure.mjs','`+mode+`'],{encoding:'utf8'})}`)
			iosWorkerFile(t, root, "process-nexttick-failure.mjs", source)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			answer, err := mobileRunTool(ctx, root, "run", json.RawMessage(`{}`), "test")
			if mode == "control" {
				if err != nil || answer.Text != "tick:timer" {
					t.Fatalf("worker nextTick control: got %q, %v", answer.Text, err)
				}
			} else if err == nil || ctx.Err() != nil {
				t.Fatalf("expected worker nextTick callback failure, got %v, context %v", err, ctx.Err())
			}
		})
	}
}
