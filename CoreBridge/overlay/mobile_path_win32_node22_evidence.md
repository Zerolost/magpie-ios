# Node 22 path/win32 evidence

## Reference

- Reference runtime: Node.js `v22.23.4` (`node --version`).
- Reference APIs: `node:path`, `node:path/posix`, and `node:path/win32`.
- Test fixture: `TestIOSNPMNodePathPosixAndWin32` in `mobile_path_win32_test.go`; worker allow-list boundary is separately checked by `TestIOSWorkerPathWin32BuiltinBoundary`.
- The fixture covers alias identity, POSIX/default independence from win32, path/win32 builtin discovery, and Node 22 vectors for normalize, join, resolve, relative, isAbsolute, dirname, basename, extname, parse, format, toNamespacedPath, and `_makeLong` identity.

## Node 22 reference expectations

These values were queried directly from Node 22.23.4:

```text
win32.normalize('C:foo\\..\\bar')                         -> 'C:bar'
win32.normalize('C:/foo/../bar/')                           -> 'C:\\bar\\'
win32.normalize('\\\\server\\share')                      -> '\\\\server\\share\\'
win32.normalize('\\\\server\\share\\a\\..\\..\\x') -> '\\\\server\\share\\x'
win32.normalize('\\\\server')                              -> '\\server'
win32.normalize('CON:/foo')                                 -> '.\\CON:foo'
win32.normalize('NUL:')                                     -> '.\\NUL:.'
win32.join('\\\\server', 'share', 'a')                     -> '\\\\server\\share\\a'
win32.resolve('C:\\a', '..', 'b')                            -> 'C:\\b'
win32.resolve('\\\\srv\\share\\a\\..\\file')        -> '\\\\srv\\share\\file'
win32.relative('C:\\a\\b', 'C:\\a\\c')                   -> '..\\c'
win32.relative('C:\\a', 'D:\\b')                           -> 'D:\\b'
win32.parse('C:\\foo\\bar.txt')                            -> {root:'C:\\', dir:'C:\\foo', base:'bar.txt', ext:'.txt', name:'bar'}
win32.parse('\\\\srv\\share\\dir\\file.txt')           -> {root:'\\\\srv\\share\\', dir:'\\\\srv\\share\\dir', base:'file.txt', ext:'.txt', name:'file'}
win32.toNamespacedPath('C:\\foo')                           -> '\\\\?\\C:\\foo'
win32.toNamespacedPath('\\\\server\\share\\foo')        -> '\\\\?\\UNC\\server\\share\\foo'
```

Drive-relative resolution depends on the host working directory. The reference shell’s Node 22.23.4 process runs from `/root`, so it reports `win32.resolve('C:foo') -> 'C:\\root\\foo'`. The iPhone runtime intentionally resolves the same input against its lexical iOS cwd (`/data` for the plugin runtime and `/package` for a worker); the mobile fixture therefore expects `C:\\data\\foo` and `C:\\data` for `C:foo` and `C:` respectively. These host-cwd-dependent values are not treated as portable fixed Node vectors.

## Deliberate boundaries

- Node 22’s public `path.matchesGlob()` is not implemented; this applies to the default/posix and win32 path objects. It is not silently approximated.
- The implementation is lexical only and does not query or access a Windows filesystem. Extended device namespace edge cases beyond the tested drive/UNC forms are not claimed as exhaustive.
- Invalid path argument type and `ERR_INVALID_ARG_TYPE` boundaries are covered; Node’s detailed value-inspection wording for arbitrary objects is not claimed to be byte-for-byte identical.

## Verification status and command

No Go test, CI, build, or distribution command was run in this task. Main-thread verification, after `CoreBridge/prepare.py` has materialized `build/core/source`, is:

```sh
cd build/core/source
go test -count=1 -timeout=3m -tags nogui ./internal/plugin -run '^(TestIOSWorkerPathWin32BuiltinBoundary|TestIOSNPMNodePathPosixAndWin32)$'
```
