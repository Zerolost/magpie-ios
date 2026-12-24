# Node stream backend evidence

Changed only the requested runtime surface:

- `CoreBridge/overlay/bun_compat.js`: added bounded Node `stream` and `stream/promises` implementations, including Readable.from, async iteration, Writable, Duplex, Transform, PassThrough, pipe/backpressure, finished, pipeline, addAbortSignal, destroy and explicit stream error paths. Added Node Buffer view fixes for ArrayBuffer offset sharing and typed-array element-copy semantics; DataView is explicitly rejected in stream chunks and preserves the existing Buffer.from empty behavior.
- `CoreBridge/overlay/mobile_node.go`: registered `stream` and `stream/promises` as worker builtins.
- `CoreBridge/overlay/mobile_stream_node_test.go`: Node 22 differential coverage for pipeline, finished callback/promise, async iteration, transform/pass-through, backpressure return values, failure, AbortSignal cancellation, bounded invalid options, and Buffer view behavior.

Not run here: Go build, Go tests, WebKit production extraction, device verification, packaging, CI. The parent agent owns those checks.

Expected verification selector:
`go test ./CoreBridge/overlay -run 'TestIOSNPMNode22Stream'`

WebKit extraction marker:
`stream-node` (tests are independent of the WebKit-only checks fixture; the production source remains the requested runtime file).
