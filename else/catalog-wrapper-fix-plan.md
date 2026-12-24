# Catalog wrapper compile fix

1. Reproduce the production generation path and inspect the generated `internal/plugin/mobile_host.go` symbol boundary.
2. Move the JS wrapper payload to a Go-embedded source file so the host source declares `mobileWrapper` in every generated package instead of relying on a text append.
3. Regenerate production sources, assert the embedded asset and symbol are present, run formatting/diff checks, and report unavailable Go/device gates honestly.

## Evidence

- `python3 CoreBridge/prepare.py` passes and regenerates `build/core/source`.
- Generated `internal/plugin/mobile_host.go` contains one `//go:embed bun_compat.js`, one `mobileWrapper` declaration, and the existing compile call; generated `bun_compat.js` is byte-identical to the overlay source.
- A standalone Go 1.23 `go test -p=1` embed fixture using the generated asset passes.
- The direct compiler probe reports `undefined: mobileWrapper` when the generated declaration is removed and reports no `mobileWrapper` diagnostic with the fixed generated host (other single-file missing-package symbols remain expected).
- `node --check` passes for both overlay and generated wrapper; `gofmt -d`, `py_compile`, and `git diff --check` are clean.
- Full production Go test is blocked in this iSH environment: installed Go is 1.23.9 while pinned upstream requires Go 1.26.8; automatic toolchain download crashes the local Go runtime. No package/device build was attempted.
