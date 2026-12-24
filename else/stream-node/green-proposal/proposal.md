# Node stream backpressure: green integration proposal

Scope: implementation proposal only. Do not apply until the shared `bun_compat.js` lock is released. No test, compile, browser, network or Git mutation was run for this handoff.

## Confirmed failures and causes

1. `TestIOSNPMNode22StreamPipelineDifferential` already exercises the sync callback path:

```js
const controlled=new Writable({highWaterMark:2,write(chunk,encoding,callback){callback()}});
const first=controlled.write(Buffer.from('x'));
const second=controlled.write(Buffer.from('y'));
```

Node 22 returns `[true,true]`; the shim returns `[true,false]`. `writeImpl` computes the result from `_length`, then `processWritable` calls `_writeHook`. A sync `_writeHook` callback currently only marks `item.called` and wraps all accounting in `later(...)`; therefore the first one-byte write remains charged to `_length` until a microtask, and the second write is counted on top of already-completed work. Node completes the internal length accounting synchronously for a sync `_write` callback, while deferring the user write callback / `drain` notification.

2. `TestIOSNPMNode22StreamUnsupportedShape` deliberately compares `new Writable({highWaterMark:-1})` with Node. `highWaterMark` currently throws `RangeError` / `ERR_OUT_OF_RANGE`; Node 22 reports `TypeError` / `ERR_INVALID_ARG_VALUE`. This is an error-class/code mismatch, not a reason to change the test.

## Exact source replacements proposed

### A. Replace Writable callback-pending state and finish guard

In `initWritable`, replace:

```js
stream._writing = false
stream._writeCallbackPending = false
```

with:

```js
stream._writing = false
stream._writeCallbacksPending = 0
```

The count is required because sync completions can queue more than one deferred user callback in a single call stack.

In `finishWritable`, replace the initial guard:

```js
if (stream._destroyed || stream._finished || !stream._ending || stream._writing || stream._writeCallbackPending || stream._writeQueue.length) return
```

with:

```js
if (stream._destroyed || stream._finished || !stream._ending || stream._writing || stream._writeCallbacksPending || stream._writeQueue.length) return
```

### B. Replace `processWritable` as a unit

Replace the current complete `processWritable` function (from `const processWritable = stream => {` through its matching closing `}`) with:

```js
const processWritable = stream => {
  if (stream._destroyed || stream._writing || stream._corked || !stream._writeQueue.length) {
    finishWritable(stream)
    return
  }
  const item = stream._writeQueue.shift()
  stream._currentItem = item
  stream._writing = true
  let sync = true
  const afterWrite = error => {
    if (!error) {
      if (stream._ending) stream.writableNeedDrain = false
      else if (stream.writableNeedDrain && stream._length === 0) {
        stream.writableNeedDrain = false
        stream.emit('drain')
      }
    }
    try {
      item.callback(error)
    } finally {
      stream._writeCallbacksPending--
      if (error) destroyNode(stream, error)
      else finishWritable(stream)
    }
  }
  const settle = (error, deferCallback) => {
    if (stream._destroyed && !error) return
    stream._writing = false
    stream._currentItem = null
    stream._length = Math.max(0, stream._length - item.size)
    stream._writeCallbacksPending++
    if (deferCallback) later(() => afterWrite(error))
    if (error) {
      if (!deferCallback) afterWrite(error)
      return
    }
    if (stream._writeQueue.length) processWritable(stream)
    else finishWritable(stream)
    if (!deferCallback) afterWrite()
  }
  const complete = error => {
    if (item.called) return
    item.called = true
    const deferCallback = sync
    if (deferCallback && !error) settle(error, true)
    else later(() => settle(error, false))
  }
  try {
    const result = stream._writeHook.call(stream, item.chunk, item.encoding, complete)
    if (result && typeof result.then === 'function') result.then(() => complete(), complete)
  } catch (error) { complete(error) }
  sync = false
}
```

Rationale for this specific split:

- A sync callback updates `_writing`, `_currentItem`, and `_length` before the outer `write()` returns, so following successful writes see the correct buffered length and return value. Sync write errors stay on the previous deferred error path so queued writes are not run after an error.
- Its user callback stays deferred; the callback/drain sequence is evaluated after the current call stack. This lets a later same-stack write affect whether the buffer has really drained.
- Drain is emitted only after length reaches zero, with `writableNeedDrain` already cleared and before the user callback. If `end()` was called in the meantime, `writableNeedDrain` is cleared but `drain` is suppressed.
- `_writeCallbacksPending` prevents `finish` from overtaking pending user write callbacks, including `end()` called by a drain listener.
- Successful queued writes begin before the prior callback is delivered, matching the underlying Node writable queue's completion path. Async `_write` completion retains the shim's existing deferred completion boundary.
- Do not change the `writeImpl` high-water result comparison except the separate zero-byte case already proposed/in source: retain the bounded buffers and return `true` for a zero-size chunk only when `_length` remains zero.

### C. Correct invalid highWaterMark error shape without relaxing caps

Inside `highWaterMark`, replace:

```js
if (!Number.isFinite(value) || value < 0) throw Object.assign(new RangeError('highWaterMark must be a non-negative number'), {code:'ERR_OUT_OF_RANGE'})
return Math.min(Math.floor(value), objectMode ? MAX_OBJECTS : MAX_BYTES)
```

with:

```js
if (!Number.isInteger(value) || value < 0) throw Object.assign(new TypeError('The value of "options.highWaterMark" is out of range. It must be an integer >= 0.'), {code:'ERR_INVALID_ARG_VALUE'})
return Math.min(value, objectMode ? MAX_OBJECTS : MAX_BYTES)
```

This matches Node's integer validation class/code for negative or fractional high-water marks. Keep the existing byte/object `Math.min` cap intact; do not remove, raise or bypass `MAX_BYTES` / `MAX_OBJECTS`.

## Regression test plan (do not weaken current differential tests)

2. Keep the existing `TestIOSNPMNode22StreamPipelineDifferential` unchanged: its `controlled` pair is already the original red case. Add a focused differential test named `TestIOSNPMNode22StreamSyncWriteBackpressureDifferential` with this source on both Node 22 and the worker:

```js
const {Writable}=require('node:stream');
(async()=>{
  const callbacks=[];
  const sink=new Writable({highWaterMark:2,write(chunk,encoding,callback){callback()}});
  const accepted=[
    sink.write('x',()=>callbacks.push({chunk:'x',length:sink.writableLength})),
    sink.write('y',()=>callbacks.push({chunk:'y',length:sink.writableLength}))
  ];
  await new Promise(resolve=>sink.end(resolve));
  process.stdout.write(JSON.stringify({accepted,callbacks,length:sink.writableLength,finished:sink.writableFinished}));
})().catch(error=>{process.stderr.write(error.stack||String(error));process.exitCode=1})
```

This must compare Node-derived output unchanged (`accepted` is `[true,true]`, both callbacks run in order, and completion reports zero length/finished) and guards against “fixing” return values by omitting callbacks. Keep the existing pipeline test too; it verifies the broader behavior and the current full JSON mismatch.
3. Retain `TestIOSNPMNode22StreamBackpressureDrainDifferential` cases: delayed `_write` at HWM 1; `end()` before completion; zero-byte write at HWM 0; multiple queued delayed writes; and `end()` called from the `drain` listener. Their differential output must retain `drain` before the write callback for an open stream, suppress it after ending, clear `writableNeedDrain` before callbacks, and complete the drain-listener-end case (not time out).
4. Keep `TestIOSNPMNode22StreamUnsupportedShape`'s existing negative-HWM Node comparison. Optionally add fractional HWM (`1.5`) as a separate input; Node's integer validation should produce `TypeError` / `ERR_INVALID_ARG_VALUE`. Do not replace the expected Node-derived result with shim-specific constants.
5. Run these exact selectors from the prepared upstream module after integration:

```sh
go test -tags nogui ./internal/plugin -run '^TestIOSNPMNode22StreamPipelineDifferential$' -count=1
go test -tags nogui ./internal/plugin -run '^TestIOSNPMNode22StreamUnsupportedShape$' -count=1
go test -tags nogui ./internal/plugin -run '^TestIOSNPMNode22StreamBackpressureDrainDifferential$' -count=1
go test -tags nogui ./internal/plugin -run '^TestIOSNPMNode22Stream' -count=1
```

These commands were not run by this proposal author. The prior iSH environment's Go toolchain/module limitation is recorded in the earlier handoff; main-thread validation should remain the acceptance source.
