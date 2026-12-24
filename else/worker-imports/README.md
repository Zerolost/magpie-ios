# npm imports resolver evidence

The resolver implementation and Node 22 baseline/host expectations for target-array fallback and package self-reference are recorded in [array-self-reference.md](array-self-reference.md).

The regression fixture is `CoreBridge/overlay/mobile_worker_imports_test.go`; it checks ESM/CJS conditions, scoped aliases, package imports and exports, array fallback, self-reference, no-match errors, and alias cycles against a Node 22 reference. The post-fix differential rerun was interrupted because the Node reference subprocess was killed; no Go test pass is claimed.

From the repository root, prepare the Go source tree and run the focused differential:

```sh
python3 CoreBridge/prepare.py
cd build/core/source
go test -tags nogui ./internal/plugin -run 'TestIOSNode22Package(TargetArray|SelfReference)Differential' -count=1
```
