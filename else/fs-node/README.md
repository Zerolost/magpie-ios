# iPhone `fs/promises` test matrix

## Scope and fixture contract

The regression coverage is in `CoreBridge/overlay/mobile_fs_node_test.go`; it changes no runtime source. The tests load a fixture-backed `mobileLoadScoped` VM with `file=<fixture>/bundle.js` and `bundleRoot=<fixture>`. This deliberately selects the normal plugin-scoped `/data` store and read-only package bundle, not a child worker.

`iosWorkerFixture` is not the right fixture for these file operations: it opens a plugin and then tests `vm.startWorker`, whose worker VM is deliberately denied data filesystem bridge calls. Using it would make `/data` checks exercise worker denial instead of the plugin-scoped filesystem contract. Every data test creates its parents with recursive `fs.promises.mkdir` before writing. The sandbox test reuses the fixture's existing package manifest as the read-only resource, avoiding extra persistent bundle files.

## Coverage

| Test | Contract covered |
| --- | --- |
| `TestIOSNode22FSPromisesOperationsDifferential` | Portable Node 22 behavior: module aliases, implemented method presence, promise return, constants, mkdir/write/append/access/stat/lstat/realpath/readdir/Dirents/file-URL read/copy/rename/unlink/rmdir/rm and missing-path result. Missing `lstat` calls are caught and compared by error code (`ENOENT`); paths and directory entries are normalized. This uses the strict Node 22 helper and fails when Node 22 is unavailable; it does not skip. |
| `TestIOSNPMFSPromisesEncodingMatrix` | UTF-8 and aliases, hex, base64/base64url, latin1/binary, ASCII, UTF-16LE/UCS-2; string and options encodings; string append; `ArrayBuffer`, typed-array view and `DataView` byte ranges. Assertions are explicit iOS expectations, not a cross-platform equivalence claim. |
| `TestIOSNPMFSPromisesErrorsAndSandbox` | Missing file and parent; `throwIfNoEntry:false` returns `undefined` per the iOS contract (kept separate from Node 22's observed async `lstat` `ENOENT`); file/directory errors; mkdir/exclusive-write cases; invalid encoding/flag/data; non-recursive removal; traversal, outside-root, colon, backslash, NUL, over-depth and overlong-component rejection. Confirms `/package` can be read/listed but is immutable, and package-to-data copy succeeds while data-to-package copy is rejected. |
| `TestIOSNPMFSPromisesQuota` | iOS limits: a 1 MiB file is accepted, append beyond that size returns `EFBIG`, and the 32-entry data-tree limit returns `ENOSPC` on the next entry. The directory plus its 31 children account for the full 32 entries. |
| `TestIOSNPMFSPromisesConcurrentAtomicUpdates` | Starts independent plugin-scoped VMs concurrently against the same `/data` store. Repeated whole-file replacements run alongside a reader loop; every observed value must be a complete submitted payload or the initial value. After all writers finish, a separate final read verifies each appended token appears exactly once with no loss, duplication or partial bytes. This exercises the storage bridge across runtimes, not merely a `Promise.all` over one JS event loop. |

The desktop comparison is restricted to portable lifecycle behavior. Sandbox policy, rejected paths, error codes, limits and package mutability are direct iOS-contract assertions. APIs not exposed by the current shim (for example file handles, watchers and chmod) are not asserted as supported.

## Relative test cost (qualitative, unmeasured)

All coverage is module-priority `fs/promises` regression work. The encoding and sandbox-contract checks are the light tier; the Node 22 differential adds a subprocess and is medium-tier; quota writes and the multi-VM storage concurrency case are the heavier tier (1 MiB payload, repeated data-tree scans, and several runtimes). These are workload estimates only, not elapsed-time measurements or product-performance claims.

## Validation handoff

From the repository root:

```sh
python3 CoreBridge/prepare.py
cd build/core/source
go test -tags=nogui ./internal/plugin -run '^(TestIOSNode22FSPromisesOperationsDifferential|TestIOSNPMFSPromisesEncodingMatrix|TestIOSNPMFSPromisesErrorsAndSandbox|TestIOSNPMFSPromisesQuota|TestIOSNPMFSPromisesConcurrentAtomicUpdates)$' -count=1
```

This delegated pass did not run tests or builds, and did not perform device validation, commit, push, release or distribution. Static formatting and diff-whitespace inspection were done only. The exact focused command above remains for the main conversation's unified test run; the differential requires Node 22 and is intentionally strict rather than skipped.
