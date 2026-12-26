package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const iosChildJob = `const [mode, value] = process.argv.slice(2)
if (mode === 'bytes') {
  process.stdout.write(Buffer.from([0, 255, 65]))
  process.stdout.write(new Uint8Array([128, 66]))
  process.stderr.write('fe00', 'hex')
} else {
  process.stdout.write(value)
  if (mode !== 'limit') process.stderr.write('warn')
  process.nextTick(() => { process.exitCode = mode === 'limit' ? 0 : mode })
}`

const iosChildProbe = `const cp = require('node:child_process')
const run = require('node:util').promisify(cp.execFile)
const command = process.execPath
const good = ['./job.cjs','0','世界']
const bad = ['./job.cjs','7','partial']
const bytes = ['./job.cjs','bytes']
const limit = ['./job.cjs','limit','abcdef']
const details = r => [r.status, r.signal, r.error?.code, r.output[0], r.stdout === r.output[1], r.stderr === r.output[2], r.stdout, r.stderr]
const result = [cp === require('child_process'), details(cp.spawnSync(command, bytes)), details(cp.spawnSync(command, bad, {encoding:'UTF-8'}))]
result.push(cp.execFileSync(command, good, {stdio:'pipe'}).toString('hex'))
try { cp.execFileSync(command, bad, {encoding:'utf8', stdio:'pipe'}) }
catch (error) { result.push(details(error)) }
const child = cp.spawn(command, bad)
const events = []
let data = ''
child.once('spawn', () => events.push('spawn'))
child.stdout.setEncoding('hex').on('data', chunk => { data += chunk })
child.once('exit', (code, signal) => events.push(['exit', code, signal]))
await new Promise(resolve => child.once('close', (code, signal) => {
  result.push([events, code, signal, child.exitCode, child.killed, data])
  resolve()
}))
let calls = 0
await new Promise(resolve => {
  let returned = false
  const order = []
  const task = cp.execFile(command, bad, {encoding:'buffer'}, (error, stdout, stderr) => {
    calls++
    order.push(['callback', returned, error?.code, error?.signal, error?.killed, stdout, stderr])
  })
  task.once('exit', code => order.push(['exit', code]))
  task.once('close', code => { result.push([order, code]); resolve() })
  returned = true
})
const pending = run(command, good)
const output = await pending
result.push([calls, pending.child.exitCode, output.stdout, output.stderr])
try { await run(command, bad, {encoding:'hex'}) }
catch (error) { result.push([error.code, error.stdout, error.stderr]) }
result.push(cp.spawnSync(command, limit, {maxBuffer:2}).error?.code)
try { await run(command, limit, {encoding:null, maxBuffer:3}) }
catch (error) { result.push([error.code, error.stdout]) }
return JSON.stringify(result)`

func iosChildTool(t *testing.T, root string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	answer, err := mobileRunTool(ctx, root, "run", json.RawMessage(`{}`), "test")
	if err != nil {
		t.Fatal(err)
	}
	return answer.Text
}

func TestIOSNPMNode22ChildProcessDifferential(t *testing.T) {
	reference := t.TempDir()
	iosNode22Write(t, reference, "job.cjs", iosChildJob)
	iosNode22Write(t, reference, "probe.cjs", `(async()=>{`+iosChildProbe+`})().then(value=>process.stdout.write(value))`)
	want := iosNode22Strict(t, reference, "probe.cjs")
	root, _ := iosWorkerFixture(t, iosChildProbe)
	iosWorkerFile(t, root, "job.cjs", iosChildJob)
	if got := iosChildTool(t, root); got != want {
		t.Fatalf("child_process: Node 22=%s, iOS=%s", want, got)
	}
}

func TestIOSNPMNode22ChildProcessInstalled(t *testing.T) {
	root := iosDiscoveryBundle(t, map[string][]byte{
		"package.json": []byte(`{"name":"worker-demo","version":"1.0.0","main":"./src/main.mjs"}`),
		"src/job.ts":   []byte(`const message:string = process.argv[2]; process.stdout.write(message + ':' + process.cwd())`),
		"src/main.mjs": []byte(`import {spawnSync} from 'node:child_process'
import {execFileSync} from 'child_process'
import {tool} from '@opencode-ai/plugin'
export default async function Plugin() {
  return { auth:{provider:'worker-demo',methods:[]}, tool:{run:tool({description:'run',args:{},execute:async()=>{
    const args = [import.meta.dirname + '/job.ts','ok']
    const out = spawnSync(process.execPath, args, {encoding:'utf8',cwd:'/package'})
    return [out.status,out.stdout,execFileSync('nodejs',args,{encoding:'utf8'})].join('|')
  }})} }
}`),
	}, "worker-demo", "1.0.0", "worker-demo")
	entry, err := AddExact(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { iosStopWorkers(root); _ = Remove(context.Background(), entry.Spec) })
	if got := iosChildTool(t, root); got != "0|ok:/package|ok:/package" {
		t.Fatalf("installed worker: %q", got)
	}
}

const iosChildDenials = `const cp = require('node:child_process')
const args = ['job.cjs']
for (const [command, argv, opts] of [
  ['external',args],['/usr/bin/node',args],['node',['-e','job.cjs']],['node',['../job.cjs']],
  ['node',['/data/job.cjs']],['node',['job.cjs','a\0b']],['node',args,{shell:true}],
  ['node',args,{env:{}}],['node',args,{detached:true}],['node',args,{input:''}],
  ['node',args,{cwd:'/data'}],['node',args,{uid:0}],['node',args,{stdio:'inherit'}]
]) {
  const result = cp.spawnSync(command, argv, opts)
  if (!result.error || result.status !== null || result.stdout !== null) throw Error('invalid launch accepted')
}
for (const name of ['missing.cjs','throws.cjs','nested.cjs','link.cjs','over.cjs','bundle.js']) {
  const result = cp.spawnSync(process.execPath,[name])
  if (!result.error || result.status !== null) throw Error('fake success: ' + name)
  if (name === 'over.cjs' && result.error.code !== 'ENOBUFS') throw Error('missing hard limit')
}
let called = 0
let sync = true
const failure = new Promise(resolve => cp.execFile('node',['missing.cjs'],{encoding:'buffer'},(error, out, err) => {
  called++
  resolve([sync, Boolean(error), Buffer.isBuffer(out), Buffer.isBuffer(err), out.length, err.length])
}))
sync = false
const values = await failure
const next = cp.execFileSync('node',args,{encoding:'utf8'})
return JSON.stringify([values,called,next])`

func TestIOSNPMNode22ChildProcessBoundaries(t *testing.T) {
	root, vm := iosWorkerFixture(t, iosChildDenials)
	iosWorkerFile(t, root, "job.cjs", `process.stdout.write('ok')`)
	iosWorkerFile(t, root, "throws.cjs", `throw Error('failure')`)
	iosWorkerFile(t, root, "nested.cjs", `require('node:child_process').spawnSync('node',['job.cjs'])`)
	iosWorkerFile(t, root, "over.cjs", `try { process.stdout.write(Buffer.alloc(65536)); process.stderr.write('!') } catch {}`)
	if err := os.Symlink(filepath.Join(root, "job.cjs"), filepath.Join(root, "link.cjs")); err != nil {
		t.Fatal(err)
	}
	if got := iosChildTool(t, root); got != `[[false,true,true,true,0,0],1,"ok"]` {
		t.Fatalf("launch error: %q", got)
	}
	for _, args := range []string{`["job.cjs",null]`, `["job.cjs","a\u0000b"]`, `["--eval.cjs"]`, `["/package/../job.cjs"]`} {
		if _, err := vm.startWorker("run", args); err == nil {
			t.Fatalf("invalid worker argv accepted: %s", args)
		}
	}
}

func TestIOSNPMNode22ChildProcessServiceLifecycle(t *testing.T) {
	root, _ := iosWorkerFixture(t, `const events = require('node:events')
const failed = spawn(process.execPath,['server.cjs','4'])
const [status] = await events.once(failed,'close')
if (failed.url || failed.kill() || status !== 4) throw Error('retained failed service')
const service = spawn(process.execPath,['server.cjs','0'])
const closed = events.once(service,'close')
await events.once(service,'spawn')
if (!service.url || !service.serviceHeaders || service.exitCode !== null) throw Error('missing service')
let endings = 0
service.stdout.once('end', () => { endings++ })
service.stderr.once('end', () => { endings++ })
if (!service.kill() || service.kill()) throw Error('incorrect cancellation')
const [code, signal] = await closed
return JSON.stringify([endings,code,signal,service.killed,service.signalCode])`)
	iosWorkerFile(t, root, "server.cjs", `require('node:http').createServer((req,res)=>res.end('ok')).listen(0,'127.0.0.1')
process.exitCode = process.argv[2]`)
	if got := iosChildTool(t, root); got != `[2,null,"SIGTERM",true,"SIGTERM"]` {
		t.Fatalf("service events: %q", got)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		iosWorkers.Lock()
		active := false
		for _, w := range iosWorkers.active {
			if w.owner == root {
				active = true
				break
			}
		}
		iosWorkers.Unlock()
		if !active {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("worker reservation leaked after service stop")
}

func TestIOSNPMNode22ChildProcessExit(t *testing.T) {
	root, _ := iosWorkerFixture(t, `const cp = require('node:child_process')
if ('exit' in process) throw Error('exit exposed to parent')
const results = []
for (const code of ['0','5','258','-1','default','bad']) {
  const result = cp.spawnSync(process.execPath, ['exit.cjs',code], {encoding:'utf8'})
  if (result.error) throw result.error
  results.push([result.status,result.stdout])
}
return JSON.stringify(results)`)
	iosWorkerFile(t, root, "exit.cjs", `const code = process.argv[2]
process.exitCode = 12
process.stdout.write('x')
try {
  if (code === 'default') process.exit()
  else process.exit(code)
} catch (error) {
  if (code !== 'bad') process.stdout.write('caught')
  process.exitCode = 9
}
process.stdout.write('y')`)
	if got := iosChildTool(t, root); got != `[[0,"x"],[5,"x"],[2,"x"],[255,"x"],[12,"x"],[9,"xy"]]` {
		t.Fatalf("process.exit interrupted incorrectly: %q", got)
	}
}
