package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestIOSNPMPythonValidation(t *testing.T) {
	for _, raw := range []string{`{}`, `[]`, `null`, `[null]`, `[1]`, `["x.py",false]`, `["x.py","\u0000"]`, `["../x.py"]`, `["/etc/x.py"]`, `["/package/../../x.py"]`, `["-c","pass"]`, `["-m.py"]`, `["x.pyc"]`, `["x.so"]`, `["x\\y.py"]`, `["x:y.py"]`, `["a.py","` + strings.Repeat("x", 16384) + `"]`} {
		if _, err := iosPythonArgs(raw, ""); err == nil {
			t.Fatalf("invalid arguments accepted: %.40s", raw)
		}
	}
	for _, input := range []string{strings.Repeat("x", 1<<20+1), "\xff"} {
		if _, err := iosPythonArgs(`["x.py"]`, input); err == nil {
			t.Fatal("invalid stdin accepted")
		}
	}
	args, err := iosPythonArgs(`["./lib/job.py","-c","世界"]`, "输入")
	if err != nil || !slices.Equal(args, []string{"/package/lib/job.py", "-c", "世界"}) {
		t.Fatal(args, err)
	}
	base := t.TempDir()
	root := filepath.Join(base, "bundle")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "outside.py")
	if err := os.WriteFile(outside, []byte("print(1)"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.py")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(base, filepath.Join(root, "other")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"link.py", "other/outside.py", "missing.py"} {
		if _, err := iosPythonExecute(context.Background(), root, []string{"/package/" + name}, ""); err == nil {
			t.Fatal("invalid script accepted", name)
		}
	}
	if err := os.Link(outside, filepath.Join(root, "hard.py")); err != nil {
		t.Fatal(err)
	}
	if _, err := iosPythonExecute(context.Background(), root, []string{"/package/hard.py"}, ""); err == nil {
		t.Fatal("hard link accepted")
	}
}

func TestIOSNPMPythonOffline(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "lib"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(name string, timeout time.Duration) (iosWorkerResult, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		raw, err := iosPythonExecute(ctx, root, []string{"/package/lib/" + name + ".py", "世界"}, `{"n":14}`)
		var result iosWorkerResult
		if err == nil {
			err = json.Unmarshal([]byte(raw), &result)
		}
		return result, err
	}
	write("lib/neighbor.py", "def triple(value): return 3 * value")
	write("common.py", `prefix = "结果"`)
	write("private.txt", "hidden")
	write("lib/job.py", `import os, sys, json, neighbor, common
assert sys.platform == 'wasi'
assert not set(os.environ) - {'PYTHONHOME', 'PYTHONPATH'}
assert not hasattr(os, 'system')
for module in ('socket', 'subprocess', 'ctypes'):
  try:
    __import__(module)
  except ImportError:
    continue
  raise AssertionError(module)
for name, mode in [('/etc/passwd', 'r'), ('/package/private.txt', 'r'), ('/package/common.py', 'w'), ('/lib/python3.14/json/__init__.py', 'w')]:
  try:
    open(name, mode)
  except OSError:
    continue
  raise AssertionError(name)
assert open('/package/common.py').read().startswith('prefix')
print(common.prefix, sys.argv[1], neighbor.triple(json.load(sys.stdin)['n']))
print('ok', file=sys.stderr)`)
	if got, err := run("job", 10*time.Second); err != nil || got != (iosWorkerResult{Stdout: "结果 世界 42\n", Stderr: "ok\n"}) {
		t.Fatalf("script returned %+v, %v", got, err)
	}
	write("lib/loop.py", "while True: pass")
	start := time.Now()
	if _, err := run("loop", time.Second); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
		t.Fatal("deadline", err, time.Since(start))
	}
	write("lib/overflow.py", `import sys
sys.stdout.write('x' * 65536)
sys.stderr.write('!')`)
	if _, err := run("overflow", 10*time.Second); !errors.Is(err, errIOSWorkerOverflow) {
		t.Fatal("combined output limit", err)
	}
	write("lib/exit.py", `import sys
sys.stdout.buffer.write(b'\xff')
sys.exit(7)`)
	if got, err := run("exit", 10*time.Second); err != nil || got != (iosWorkerResult{StdoutHex: "ff", Status: 7}) {
		t.Fatal("fresh instance after abort", got, err)
	}
}
