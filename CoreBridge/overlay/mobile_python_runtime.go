package plugin

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"path"
	"strings"
	"sync"
	"testing/fstest"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/experimental/sysfs"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

type iosPythonEngine struct {
	runtime wazero.Runtime
	program wazero.CompiledModule
	library fstest.MapFS
}

var iosPythonJobs = sync.OnceValue(func() chan func(*iosPythonEngine) {
	jobs := make(chan func(*iosPythonEngine))
	go func() {
		var engine *iosPythonEngine
		var idle <-chan time.Time
		for {
			select {
			case job := <-jobs:
				if engine == nil {
					engine = iosPythonPrepare()
				}
				job(engine)
				idle = time.After(30 * time.Second)
			case <-idle:
				if engine != nil {
					engine.runtime.Close(context.Background())
					engine = nil
				}
				idle = nil
			}
		}
	}()
	return jobs
})

func iosPythonRun(ctx context.Context, files fstest.MapFS, args []string, input string) (string, error) {
	var output string
	var err error
	done := make(chan struct{})
	job := func(engine *iosPythonEngine) {
		defer close(done)
		if engine == nil {
			err = errMobile
		} else if ctx.Err() == nil {
			output, err = engine.run(ctx, files, args, input)
		} else {
			err = ctx.Err()
		}
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case iosPythonJobs() <- job:
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-done:
		return output, err
	}
}

func iosPythonPrepare() *iosPythonEngine {
	bundle, err := zip.NewReader(strings.NewReader(iosPythonArchive), int64(len(iosPythonArchive)))
	if err != nil {
		return nil
	}
	library := fstest.MapFS{}
	for _, file := range bundle.File {
		if strings.HasPrefix(file.Name, "lib/python3.14/") && (strings.HasSuffix(file.Name, ".py") || strings.HasSuffix(file.Name, ".pyc")) {
			data, err := fs.ReadFile(bundle, file.Name)
			if err != nil {
				return nil
			}
			library[file.Name] = &fstest.MapFile{Data: data, Mode: 0444}
		}
	}
	wasm, err := fs.ReadFile(bundle, "python.wasm")
	if err != nil {
		return nil
	}
	ctx := context.Background()
	config := wazero.NewRuntimeConfigInterpreter().WithCloseOnContextDone(true).WithDebugInfoEnabled(false).WithMemoryLimitPages(1024)
	runtime := wazero.NewRuntimeWithConfig(ctx, config)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, runtime); err != nil {
		runtime.Close(ctx)
		return nil
	}
	program, err := runtime.CompileModule(ctx, wasm)
	if err != nil {
		runtime.Close(ctx)
		return nil
	}
	return &iosPythonEngine{runtime: runtime, program: program, library: library}
}

type iosPythonFS struct {
	files fstest.MapFS
	opens int
}

func (s *iosPythonFS) Open(name string) (fs.File, error) {
	if s.opens >= 2048 {
		return nil, fs.ErrPermission
	}
	s.opens++
	return s.files.Open(name)
}

type iosPythonOutput struct {
	buffer *strings.Builder
	left   *int
	cancel context.CancelCauseFunc
}

func (w iosPythonOutput) Write(p []byte) (int, error) {
	if len(p) > *w.left {
		w.cancel(errIOSWorkerOverflow)
		return 0, errIOSWorkerOverflow
	}
	*w.left -= len(p)
	return w.buffer.Write(p)
}

func (e *iosPythonEngine) run(parent context.Context, files fstest.MapFS, args []string, input string) (string, error) {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	maps.Copy(files, e.library)
	mount := &sysfs.ReadFS{FS: &sysfs.AdaptFS{FS: &iosPythonFS{files: files}}}
	sandbox := wazero.NewFSConfig().(sysfs.FSConfig).WithSysFSMount(mount, "/")
	var stdout, stderr strings.Builder
	left := 64 << 10
	argv := append([]string{"python3", "-B", "-S", "-P", "-u", "-X", "utf8"}, args...)
	config := wazero.NewModuleConfig().WithName("").WithArgs(argv...).WithFSConfig(sandbox).
		WithEnv("PYTHONHOME", "/").WithEnv("PYTHONPATH", "/lib/python3.14:"+path.Dir(args[0])+":/package").
		WithStdin(strings.NewReader(input)).WithStdout(iosPythonOutput{&stdout, &left, cancel}).
		WithStderr(iosPythonOutput{&stderr, &left, cancel}).WithSysNanotime().WithNanosleep(func(ns int64) {
		select {
		case <-ctx.Done():
		case <-time.After(time.Duration(ns)):
		}
	})
	instance, err := e.runtime.InstantiateModule(ctx, e.program, config)
	if instance != nil {
		instance.Close(context.Background())
	}
	if cause := context.Cause(ctx); cause != nil {
		return "", cause
	}
	var result iosWorkerResult
	if err != nil {
		var exit *sys.ExitError
		if !errors.As(err, &exit) {
			return "", errMobile
		}
		result.Status = uint8(exit.ExitCode())
	}
	result.Stdout, result.StdoutHex = iosWorkerOutput(stdout.String())
	result.Stderr, result.StderrHex = iosWorkerOutput(stderr.String())
	data, err := json.Marshal(result)
	return string(data), err
}
