from pathlib import Path


def apply(root: Path) -> None:
  changes: dict[Path, str] = {}

  def edit(path: Path, old: str, new: str) -> None:
    text: str = changes[path] if path in changes else path.read_text()
    if text.count(old) != 1:
      raise RuntimeError(f"Expected one platform patch anchor in {path}: {old[:80]!r}")
    changes[path] = text.replace(old, new)

  procdir: Path = root / 'internal/proc'
  edit(procdir / 'exec_darwin.go', '//go:build darwin && cgo\n', '//go:build darwin && cgo && !ios\n')
  changes[procdir / 'exec_ios.go'] = '''package proc

import "errors"

func Exec(path string, argv, env []string) error { return errors.ErrUnsupported }
'''
  edit(procdir / 'exec_unix.go', '//go:build !windows && !(darwin && cgo)\n', '//go:build !windows && !ios && !(darwin && cgo)\n')

  agent: Path = root / "internal/agent"
  edit(agent / "launchenv_darwin.go", "//go:build darwin && cgo\n", "//go:build darwin && cgo && !ios\n")
  edit(agent / "launchenv_nocgo.go", "//go:build darwin && !cgo\n", "//go:build darwin && (!cgo || ios)\n")
  env: Path = agent / "cursorlocal_env_darwin.go"
  edit(env, '\t"os/exec"\n', '\t"os/exec"\n\t"runtime"\n')
  for signature, result in (
    ("func setUserEnv(env map[string]string) error {", "errors.ErrUnsupported"),
    ("func userEnvNow() (map[string]string, error) {", "nil, errors.ErrUnsupported"),
  ):
    edit(env, signature, signature + '\n\tif runtime.GOOS == "ios" {\n\t\treturn ' + result + '\n\t}')

  proxy: Path = root / "internal/netproxy"
  mac: Path = proxy / "sysproxy_darwin.go"
  ios: Path = proxy / "sysproxy_ios.go"
  changes[ios] = mac.read_text()
  edit(mac, "//go:build cgo\n", "//go:build cgo && !ios\n")
  edit(ios, "-framework SystemConfiguration", "-framework CFNetwork")
  edit(ios, "#include <SystemConfiguration/SystemConfiguration.h>", "#include <CFNetwork/CFNetwork.h>")
  edit(ios, '''\tSCDynamicStoreRef store = SCDynamicStoreCreate(NULL, CFSTR("magpie"), NULL, NULL);
\tif (store == NULL) return NULL;
\tCFDictionaryRef d = SCDynamicStoreCopyProxies(store);
\tif (d == NULL && SCError() == kSCStatusNoKey) d = CFDictionaryCreate(NULL, NULL, NULL, 0, NULL, NULL);
\tCFRelease(store);''', '\tCFDictionaryRef d = CFNetworkCopySystemProxySettings();')
  edit(proxy / "system_darwin.go", "//go:build !cgo\n", "//go:build !cgo && !ios\n")
  changes[proxy / "system_ios.go"] = '''//go:build !cgo

package netproxy

func system() (Proxy, bool) { return Proxy{}, false }
'''

  gateway: Path = root / "internal/gateway"
  edit(gateway / "artifacts_desktop_pty_darwin.go", "//go:build darwin\n", "//go:build darwin && !ios\n")
  edit(gateway / "artifacts_desktop_pty_other.go", "//go:build !darwin && !linux && !windows\n",
       "//go:build ios || (!darwin && !linux && !windows)\n")
  proc: Path = gateway / "artifacts_desktop_proc.go"
  edit(proc, '\t"os/exec"\n', '\t"os/exec"\n\t"runtime"\n')
  for signature in (
    "func (st *desktopState) spawn(args []any, pty bool) map[string]any {",
    "func (st *desktopState) exec(ctx context.Context, args []any) map[string]any {",
    "func handleDesktopChildProcess(ctx context.Context, st *desktopState, method string, args []any) map[string]any {",
    "func handleDesktopPTY(st *desktopState, method string, args []any) map[string]any {",
  ):
    edit(proc, signature, signature + '''
\tif runtime.GOOS == "ios" {
\t\treturn desktopErr("ENOTSUP", "desktop processes and PTYs are unavailable on iOS")
\t}''')

  for path, text in changes.items():
    path.write_text(text)
