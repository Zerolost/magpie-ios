package plugin

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"
	"syscall"
	"testing/fstest"
	"time"
	"unicode/utf8"
)

var iosPythonSlot = make(chan struct{}, 1)

func iosPythonArgs(raw, input string) ([]string, error) {
	var values []any
	if len(raw) > 16384 || len(input) > 1<<20 || !utf8.ValidString(raw) || !utf8.ValidString(input) || json.Unmarshal([]byte(raw), &values) != nil || len(values) == 0 || len(values) > 64 {
		return nil, errMobile
	}
	args := make([]string, len(values))
	for i, value := range values {
		arg, ok := value.(string)
		if !ok || strings.IndexByte(arg, 0) >= 0 {
			return nil, errMobile
		}
		args[i] = arg
	}
	name := strings.TrimPrefix(strings.TrimPrefix(args[0], "/package/"), "./")
	if _, err := safeIOSPackagePath(name); err != nil || strings.HasPrefix(name, "-") || !strings.HasSuffix(name, ".py") || len(name) > 1024 {
		return nil, errMobile
	}
	args[0] = "/package/" + name
	return args, nil
}

type iosPythonPackage struct {
	files     fstest.MapFS
	remaining int64
	entries   int
}

func (p *iosPythonPackage) collect(ctx context.Context, root *os.Root, prefix string, depth int) error {
	dir, err := root.Open(".")
	if err != nil {
		return errMobile
	}
	defer dir.Close()
	for {
		entries, err := dir.ReadDir(64)
		if err == io.EOF {
			return nil
		}
		p.entries += len(entries)
		if err != nil || p.entries > 4096 {
			return errMobile
		}
		for _, entry := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") || entry.Type()&os.ModeSymlink != 0 || len(prefix)+len(name) > 1032 {
				continue
			}
			if entry.IsDir() && depth < 20 {
				child, err := iosChildDir(root, name, false)
				if err != nil {
					return errMobile
				}
				err = p.collect(ctx, child, prefix+name+"/", depth+1)
				child.Close()
				if err != nil {
					return err
				}
			} else if entry.Type().IsRegular() && strings.HasSuffix(name, ".py") {
				if len(p.files) >= 256 {
					return errMobile
				}
				data, err := p.read(root, name)
				if err != nil {
					return err
				}
				p.files[prefix+name] = &fstest.MapFile{Data: data, Mode: 0444}
			}
		}
	}
}

func (p *iosPythonPackage) read(root *os.Root, name string) ([]byte, error) {
	expected, err := root.Lstat(name)
	if err != nil || !expected.Mode().IsRegular() {
		return nil, errMobile
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errMobile
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !os.SameFile(info, expected) || !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > 1<<20 || info.Size() > p.remaining {
		return nil, errMobile
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return nil, errMobile
	}
	data := make([]byte, info.Size())
	if _, err := io.ReadFull(file, data); err != nil {
		return nil, errMobile
	}
	p.remaining -= info.Size()
	return data, nil
}

func iosPythonExecute(ctx context.Context, bundle string, args []string, input string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case iosPythonSlot <- struct{}{}:
		defer func() { <-iosPythonSlot }()
	}
	root, err := iosCheckedRoot(bundle)
	if err != nil {
		return "", errMobile
	}
	pkg := iosPythonPackage{files: fstest.MapFS{}, remaining: 4 << 20}
	err = pkg.collect(ctx, root, "package/", 0)
	root.Close()
	if err != nil {
		return "", err
	}
	if pkg.files[args[0][1:]] == nil {
		return "", errMobile
	}
	return iosPythonRun(ctx, pkg.files, args, input)
}

func (vm *mobileVM) runPython(raw, input string) (string, error) {
	args, err := iosPythonArgs(raw, input)
	if err != nil {
		return "", err
	}
	worker, err := vm.reserveWorker(false)
	if err != nil {
		return "", err
	}
	defer worker.release()
	ctx, cancel := context.WithTimeout(worker.ctx, 10*time.Second)
	defer cancel()
	return iosPythonExecute(ctx, vm.bundleRoot, args, input)
}
