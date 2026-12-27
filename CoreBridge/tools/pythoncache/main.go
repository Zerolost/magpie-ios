package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

const program = `import sys, marshal, _frozen_importlib_external as loader
for name in sys.argv[1:]:
  with open(name, 'rb') as source:
    code = compile(source.read(), name, 'exec', dont_inherit=True, optimize=0)
  body = loader._code_to_timestamp_pyc(code, 0, 0)
  if marshal.loads(body[16:]) != code:
    raise ValueError(name)
  with open(name+'c', 'xb') as target:
    target.write(body)
`

func main() {
	root := os.Args[1]
	data, err := os.ReadFile(filepath.Join(root, "python.wasm"))
	if err != nil {
		panic(err)
	}
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().WithMemoryLimitPages(1024).WithDebugInfoEnabled(false))
	defer rt.Close(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	args := append([]string{"python3", "-B", "-S", "-P", "-u", "-X", "utf8", "-c", program}, os.Args[2:]...)
	config := wazero.NewModuleConfig().WithArgs(args...).WithEnv("PYTHONHOME", "/").WithEnv("PYTHONPATH", "/lib/python3.14").WithEnv("PYTHONHASHSEED", "0").WithFSConfig(wazero.NewFSConfig().WithDirMount(root, "/")).WithStderr(os.Stderr)
	if _, err := rt.InstantiateWithConfig(ctx, data, config); err != nil {
		panic(err)
	}
}
