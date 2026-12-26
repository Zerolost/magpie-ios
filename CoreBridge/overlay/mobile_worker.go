package plugin

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/MoeForge/moejs"
	"github.com/evanw/esbuild/pkg/api"
	"github.com/google/uuid"
)

type iosWorker struct {
	id, owner, spec, listener, argv string
	stdout, stderr                  strings.Builder
	cancel                          context.CancelFunc
	ctx                             context.Context
	service                         bool
	status                          uint8
	overflow, exited                bool
}

type iosWorkerResult struct {
	Handle    string `json:"handle"`
	Status    uint8  `json:"status"`
	StdoutHex string `json:"stdoutHex,omitempty"`
	StderrHex string `json:"stderrHex,omitempty"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	Port      int    `json:"port"`
	Access    string `json:"access,omitempty"`
}

var iosWorkers = struct {
	sync.Mutex
	active map[string]*iosWorker
	closed bool
}{active: make(map[string]*iosWorker)}

func iosStopWorkers(specs ...string) {
	iosWorkers.Lock()
	defer iosWorkers.Unlock()
	for _, w := range iosWorkers.active {
		stop := len(specs) == 0
		for _, spec := range specs {
			if spec == w.spec || spec == w.owner || spec == Name(w.spec) {
				stop = true
				break
			}
		}
		if stop {
			w.cancel()
		}
	}
}

func iosWorkerState(closed bool) {
	iosWorkers.Lock()
	iosWorkers.closed = closed
	iosWorkers.Unlock()
	if closed {
		iosStopWorkers()
	}
}

func ResumeIOSWorkers() {
	iosWorkerState(false)
}

func (w *iosWorker) release() {
	w.cancel()
	if w.listener != "" {
		mobileHTTPClose(w.listener)
	}
	iosWorkers.Lock()
	delete(iosWorkers.active, w.id)
	iosWorkers.Unlock()
}

func (vm *mobileVM) stopWorker(id string) bool {
	iosWorkers.Lock()
	defer iosWorkers.Unlock()
	w := iosWorkers.active[id]
	if w == nil || w.ctx.Err() != nil || vm.validationOnly || vm.worker != nil || vm.bundleRoot != w.owner {
		return false
	}
	w.cancel()
	return true
}

func (vm *mobileVM) reserveWorker(service bool) (*iosWorker, error) {
	if vm.worker != nil || vm.validationOnly || vm.bundleRoot == "" || vm.ctx.Err() != nil {
		return nil, errMobile
	}
	iosWorkers.Lock()
	defer iosWorkers.Unlock()
	if iosWorkers.closed || len(iosWorkers.active) >= 4 {
		return nil, errMobile
	}
	count := 0
	for _, w := range iosWorkers.active {
		if w.owner == vm.bundleRoot {
			count++
		}
	}
	if count >= 2 {
		return nil, errMobile
	}
	installed, err := IOSActiveCatalog()
	if err != nil {
		return nil, errMobile
	}
	for _, e := range installed.Entries {
		entry, ok := installed.provider(e)
		if !ok || entry != vm.file || filepath.Dir(entry) != vm.bundleRoot {
			continue
		}
		parent := vm.ctx
		if service {
			parent = context.Background()
		}
		ctx, cancel := context.WithCancel(parent)
		w := &iosWorker{id: uuid.NewString(), owner: vm.bundleRoot, spec: e.Spec, ctx: ctx, cancel: cancel, service: service}
		iosWorkers.active[w.id] = w
		return w, nil
	}
	return nil, errMobile
}

func (vm *mobileVM) workerModule(name string) (string, error) {
	for _, suffix := range []string{"", ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts", ".json", "/index.js", "/index.mjs", "/index.cjs", "/index.ts", "/index.mts", "/index.cts", "/index.json"} {
		path := name + suffix
		file, info, err := mobileBundleResource(vm, path)
		if err == nil && info.Mode().IsRegular() && info.Size() <= mobileLimit && file != vm.file {
			return path, nil
		}
	}
	return "", errMobile
}

func iosWorkerObject(raw json.RawMessage) ([]struct {
	key   string
	value json.RawMessage
}, bool) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, false
	}
	var entries []struct {
		key   string
		value json.RawMessage
	}
	for decoder.More() {
		token, err = decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return nil, false
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, false
		}
		entries = append(entries, struct {
			key   string
			value json.RawMessage
		}{key: key, value: value})
	}
	if _, err = decoder.Token(); err != nil {
		return nil, false
	}
	return entries, true
}

func iosWorkerConditions(kind api.ResolveKind) map[string]bool {
	conditions := map[string]bool{"ios": true, "browser": true, "node": true, "default": true}
	if kind == api.ResolveJSRequireCall || kind == api.ResolveJSRequireResolve {
		conditions["require"] = true
	} else {
		conditions["import"] = true
	}
	return conditions
}

func iosWorkerConditionalTarget(raw json.RawMessage, conditions map[string]bool, wildcard string, allowExternal bool) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return "", false
	}
	if bytes.Equal(raw, []byte("null")) {
		return "", true
	}
	var target string
	if json.Unmarshal(raw, &target) == nil {
		return strings.ReplaceAll(target, "*", wildcard), true
	}
	if raw[0] == '[' {
		var candidates []json.RawMessage
		if json.Unmarshal(raw, &candidates) != nil {
			return "", false
		}
		for _, candidate := range candidates {
			target, matched := iosWorkerConditionalTarget(candidate, conditions, wildcard, allowExternal)
			if matched && iosWorkerValidTarget(target, allowExternal) {
				return target, true
			}
		}
		return "", false
	}
	entries, ok := iosWorkerObject(raw)
	if !ok {
		return "", false
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.key, ".") || !conditions[entry.key] {
			continue
		}
		if target, matched := iosWorkerConditionalTarget(entry.value, conditions, wildcard, allowExternal); matched {
			return target, true
		}
	}
	return "", false
}

func iosWorkerValidTarget(target string, allowExternal bool) bool {
	if strings.HasPrefix(target, "./") {
		_, ok := iosWorkerPackageTarget(target)
		return ok
	}
	if !allowExternal || target == "" || len(target) > 512 || target == "#" || strings.HasPrefix(target, "#/") {
		return false
	}
	if iosWorkerBuiltin(target) {
		return true
	}
	_, err := safeIOSPackagePath(target)
	return err == nil
}

func iosWorkerMappedTarget(entries []struct {
	key   string
	value json.RawMessage
}, key string, conditions map[string]bool, allowExternal bool) (string, bool) {
	for _, entry := range entries {
		if entry.key == key {
			return iosWorkerConditionalTarget(entry.value, conditions, "", allowExternal)
		}
	}
	bestPrefix, bestSuffix, best := -1, -1, -1
	for index, entry := range entries {
		star := strings.IndexByte(entry.key, '*')
		if star < 0 || strings.Count(entry.key, "*") != 1 {
			continue
		}
		prefix, suffix := entry.key[:star], entry.key[star+1:]
		if !strings.HasPrefix(key, prefix) || !strings.HasSuffix(key, suffix) || len(key) < len(prefix)+len(suffix) {
			continue
		}
		if len(prefix) < bestPrefix || len(prefix) == bestPrefix && len(suffix) <= bestSuffix {
			continue
		}
		bestPrefix, bestSuffix, best = len(prefix), len(suffix), index
	}
	if best < 0 {
		return "", false
	}
	entry := entries[best]
	star := strings.IndexByte(entry.key, '*')
	prefix, suffix := entry.key[:star], entry.key[star+1:]
	wildcard := key[len(prefix) : len(key)-len(suffix)]
	return iosWorkerConditionalTarget(entry.value, conditions, wildcard, allowExternal)
}

func iosWorkerExportTarget(raw json.RawMessage, subpath string, conditions map[string]bool) (string, bool) {
	key := "."
	if subpath != "" {
		key += "/" + subpath
	}
	entries, isObject := iosWorkerObject(raw)
	if !isObject {
		if subpath != "" {
			return "", false
		}
		return iosWorkerConditionalTarget(raw, conditions, "", false)
	}
	hasSubpath := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.key, ".") {
			hasSubpath = true
			break
		}
	}
	if !hasSubpath {
		if subpath != "" {
			return "", false
		}
		return iosWorkerConditionalTarget(raw, conditions, "", false)
	}
	return iosWorkerMappedTarget(entries, key, conditions, false)
}

func iosWorkerImportsTarget(raw json.RawMessage, specifier string, conditions map[string]bool) (string, bool) {
	entries, ok := iosWorkerObject(raw)
	if !ok {
		return "", false
	}
	return iosWorkerMappedTarget(entries, specifier, conditions, true)
}

func iosWorkerPackageTarget(target string) (string, bool) {
	if !strings.HasPrefix(target, "./") {
		return "", false
	}
	clean, err := safeIOSPackagePath(strings.TrimPrefix(target, "./"))
	return clean, err == nil
}

func iosWorkerBrowserTarget(raw json.RawMessage, candidate string) (string, bool, bool) {
	entries, ok := iosWorkerObject(raw)
	if !ok {
		return "", false, false
	}
	key := "./" + strings.TrimPrefix(candidate, "./")
	for _, entry := range entries {
		if entry.key != key {
			continue
		}
		target := iosNPMString(entry.value)
		if target == "" {
			return "", true, false
		}
		return target, true, true
	}
	return candidate, false, true
}

func (vm *mobileVM) workerPackageTarget(pkg, subpath string, manifest map[string]json.RawMessage, kind api.ResolveKind) (string, error) {
	if exports := manifest["exports"]; len(exports) > 0 {
		target, ok := iosWorkerExportTarget(exports, subpath, iosWorkerConditions(kind))
		if !ok {
			return "", errMobile
		}
		clean, ok := iosWorkerPackageTarget(target)
		if !ok {
			return "", errMobile
		}
		return vm.workerModule(filepath.Join(pkg, clean))
	}
	if subpath != "" {
		candidate := subpath
		if browser := manifest["browser"]; len(browser) > 0 {
			if rewritten, found, valid := iosWorkerBrowserTarget(browser, candidate); found {
				if !valid {
					return "", errMobile
				}
				candidate = rewritten
			}
		}
		clean, err := safeIOSPackagePath(strings.TrimPrefix(candidate, "./"))
		if err != nil {
			return "", errMobile
		}
		return vm.workerModule(filepath.Join(pkg, clean))
	}
	candidates := []string{}
	if browser := iosNPMString(manifest["browser"]); browser != "" {
		candidates = append(candidates, browser)
	}
	candidates = append(candidates, iosNPMString(manifest["module"]), iosNPMString(manifest["main"]))
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if browser := manifest["browser"]; len(browser) > 0 {
			if rewritten, found, valid := iosWorkerBrowserTarget(browser, candidate); found {
				if !valid {
					continue
				}
				candidate = rewritten
			}
		}
		clean, err := safeIOSPackagePath(strings.TrimPrefix(candidate, "./"))
		if err != nil {
			continue
		}
		if path, err := vm.workerModule(filepath.Join(pkg, clean)); err == nil {
			return path, nil
		}
	}
	return vm.workerModule(pkg)
}

type iosWorkerImportState struct {
	active map[string]bool
}

func (vm *mobileVM) workerManifestMissing(path string) bool {
	clean, err := safeIOSPackagePath(filepath.ToSlash(path))
	if err != nil || vm.bundleRoot == "" {
		return false
	}
	current := vm.bundleRoot
	parts := strings.Split(filepath.ToSlash(clean), "/")
	for index, part := range parts {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, filepath.FromSlash(part))
		info, statErr := os.Lstat(current)
		if errors.Is(statErr, os.ErrNotExist) {
			return true
		}
		if statErr != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		if index < len(parts)-1 && !info.IsDir() {
			return false
		}
	}
	return false
}

func (vm *mobileVM) workerReadManifest(path string) (map[string]json.RawMessage, bool, error) {
	manifestPath, info, err := mobileBundleResource(vm, filepath.ToSlash(path))
	if err != nil {
		if vm.workerManifestMissing(path) {
			return nil, false, nil
		}
		return nil, true, errMobile
	}
	if !info.Mode().IsRegular() || info.Size() > 65536 {
		return nil, true, errMobile
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, true, errMobile
	}
	var manifest map[string]json.RawMessage
	if json.Unmarshal(data, &manifest) != nil {
		return nil, true, errMobile
	}
	return manifest, true, nil
}

func (vm *mobileVM) workerPackageScope(importer string) (string, map[string]json.RawMessage, error) {
	dir := filepath.Dir(importer)
	for {
		manifest, found, err := vm.workerReadManifest(filepath.Join(dir, "package.json"))
		if err != nil {
			return "", nil, err
		}
		if found {
			return dir, manifest, nil
		}
		if dir == "." {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", nil, errMobile
}

func (vm *mobileVM) workerImportAlias(importer, target string, kind api.ResolveKind, state *iosWorkerImportState) (string, error) {
	scope, manifest, err := vm.workerPackageScope(importer)
	if err != nil {
		return "", errMobile
	}
	imports, ok := manifest["imports"]
	if !ok {
		return "", errMobile
	}
	resolved, matched := iosWorkerImportsTarget(imports, target, iosWorkerConditions(kind))
	if !matched || resolved == "" {
		return "", errMobile
	}
	key := filepath.ToSlash(scope) + "\x00" + target
	if state.active[key] {
		return "", errMobile
	}
	state.active[key] = true
	defer delete(state.active, key)
	if strings.HasPrefix(resolved, "./") {
		clean, ok := iosWorkerPackageTarget(resolved)
		if !ok {
			return "", errMobile
		}
		return vm.workerModule(filepath.Join(scope, clean))
	}
	if strings.HasPrefix(resolved, "#") {
		if resolved == "#" || strings.HasPrefix(resolved, "#/") {
			return "", errMobile
		}
		return vm.workerImportWithState(filepath.Join(scope, "package.json"), resolved, kind, state)
	}
	if iosWorkerBuiltin(resolved) {
		return resolved, nil
	}
	if _, err := safeIOSPackagePath(resolved); err != nil || len(resolved) > 512 {
		return "", errMobile
	}
	return vm.workerImportWithState(filepath.Join(scope, "package.json"), resolved, kind, state)
}

func (vm *mobileVM) workerImportWithState(importer, target string, kind api.ResolveKind, state *iosWorkerImportState) (string, error) {
	if len(target) > 512 {
		return "", errMobile
	}
	if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") {
		return vm.workerModule(filepath.Join(filepath.Dir(importer), filepath.FromSlash(target)))
	}
	if _, err := safeIOSPackagePath(target); err != nil {
		return "", errMobile
	}
	if strings.HasPrefix(target, "#") {
		if target == "#" || strings.HasPrefix(target, "#/") {
			return "", errMobile
		}
		return vm.workerImportAlias(importer, target, kind, state)
	}
	parts := strings.Split(target, "/")
	packageParts := 1
	if strings.HasPrefix(target, "@") {
		if len(parts) < 2 || parts[1] == "" {
			return "", errMobile
		}
		packageParts = 2
	}
	if len(parts) < packageParts {
		return "", errMobile
	}
	packageName := strings.Join(parts[:packageParts], "/")
	subpath := strings.Join(parts[packageParts:], "/")
	if scope, manifest, scopeErr := vm.workerPackageScope(importer); scopeErr == nil && len(manifest["exports"]) > 0 && iosNPMString(manifest["name"]) == packageName {
		return vm.workerPackageTarget(scope, subpath, manifest, kind)
	}
	dir := filepath.Dir(importer)
	for {
		pkg := filepath.Join(dir, "node_modules", filepath.FromSlash(packageName))
		manifest, found, manifestErr := vm.workerReadManifest(filepath.Join(pkg, "package.json"))
		if manifestErr != nil {
			return "", errMobile
		}
		if found {
			return vm.workerPackageTarget(pkg, subpath, manifest, kind)
		}
		if subpath != "" {
			if path, pathErr := vm.workerModule(filepath.Join(pkg, filepath.FromSlash(subpath))); pathErr == nil {
				return path, nil
			}
		} else if path, pathErr := vm.workerModule(pkg); pathErr == nil {
			return path, nil
		}
		if dir == "." {
			break
		}
		dir = filepath.Dir(dir)
	}
	return "", errMobile
}

func (vm *mobileVM) workerImport(importer, target string, kind api.ResolveKind) (string, error) {
	return vm.workerImportWithState(importer, target, kind, &iosWorkerImportState{active: make(map[string]bool)})
}

func (vm *mobileVM) workerSource(name string) (string, error) {
	switch filepath.Ext(name) {
	case ".js", ".cjs", ".mjs", ".ts", ".mts", ".cts":
	default:
		return "", errMobile
	}
	var lock sync.Mutex
	remaining := 4 * mobileLimit
	files := 128
	modules := api.Plugin{Name: "ios-worker", Setup: func(build api.PluginBuild) {
		build.OnResolve(api.OnResolveOptions{Filter: ".*"}, func(args api.OnResolveArgs) (api.OnResolveResult, error) {
			if args.Kind == api.ResolveEntryPoint {
				return api.OnResolveResult{Path: name, Namespace: "ios-worker"}, nil
			}
			if iosWorkerBuiltin(args.Path) {
				return api.OnResolveResult{Path: args.Path, External: true}, nil
			}
			path, err := vm.workerImport(args.Importer, args.Path, args.Kind)
			if err != nil {
				return api.OnResolveResult{Path: path, Namespace: "ios-worker"}, err
			}
			if iosWorkerBuiltin(path) {
				return api.OnResolveResult{Path: path, External: true}, nil
			}
			return api.OnResolveResult{Path: path, Namespace: "ios-worker"}, nil
		})
		build.OnLoad(api.OnLoadOptions{Filter: ".*", Namespace: "ios-worker"}, func(args api.OnLoadArgs) (api.OnLoadResult, error) {
			file, info, err := mobileBundleResource(vm, args.Path)
			if err != nil || !info.Mode().IsRegular() || info.Size() > mobileLimit || file == vm.file {
				return api.OnLoadResult{}, errMobile
			}
			lock.Lock()
			files--
			remaining -= int(info.Size())
			ok := files >= 0 && remaining >= 0
			lock.Unlock()
			if !ok {
				return api.OnLoadResult{}, errMobile
			}
			loader := api.LoaderJS
			switch filepath.Ext(args.Path) {
			case ".js", ".cjs", ".mjs":
			case ".ts", ".mts", ".cts":
				loader = api.LoaderTS
			case ".json":
				loader = api.LoaderJSON
			default:
				return api.OnLoadResult{}, errMobile
			}
			data, err := os.ReadFile(file)
			if err != nil || !utf8.Valid(data) || len(data) > mobileLimit {
				return api.OnLoadResult{}, errMobile
			}
			src, err := IOSModuleSource(string(data), args.Path, loader)
			return api.OnLoadResult{Contents: &src, Loader: loader}, err
		})
	}}
	code := api.Build(api.BuildOptions{EntryPoints: []string{"./" + name}, Bundle: true, Write: false, Plugins: []api.Plugin{modules}, Format: api.FormatCommonJS, Target: api.ES2020, Platform: api.PlatformNeutral, TsconfigRaw: "{}", LogLevel: api.LogLevelSilent})
	if len(code.Errors) > 0 || len(code.OutputFiles) != 1 || len(code.OutputFiles[0].Contents) > 2*mobileLimit {
		return "", errMobile
	}
	return string(code.OutputFiles[0].Contents), nil
}

const iosWorkerOutputLimit = 64 << 10

var errIOSWorkerOverflow = errors.New("ENOBUFS: 插件子任务输出超过 64 KiB")
var errIOSWorkerExit = errors.New("plugin worker exit")

func (w *iosWorker) write(stream, text string) error {
	if w.overflow {
		return errIOSWorkerOverflow
	}
	if stream == "exitCode" || stream == "exit" {
		code, err := strconv.ParseUint(text, 10, 8)
		if err != nil {
			return errMobile
		}
		w.status = uint8(code)
		if stream == "exit" {
			w.exited = true
			return &moejs.InterruptedError{Value: errIOSWorkerExit}
		}
		return nil
	}
	remaining := iosWorkerOutputLimit - w.stdout.Len() - w.stderr.Len()
	if stream == "stdoutHex" || stream == "stderrHex" {
		if len(text) > 2*remaining {
			w.overflow = true
			return errIOSWorkerOverflow
		}
		data, err := hex.DecodeString(text)
		if err != nil {
			return errMobile
		}
		text = string(data)
		stream = strings.TrimSuffix(stream, "Hex")
	}
	if stream == "overflow" || len(text) > remaining {
		w.overflow = true
		return errIOSWorkerOverflow
	}
	switch stream {
	case "stdout":
		w.stdout.WriteString(text)
	case "stderr":
		w.stderr.WriteString(text)
	default:
		return errMobile
	}
	return nil
}

func iosWorkerOutput(raw string) (string, string) {
	if utf8.ValidString(raw) {
		return raw, ""
	}
	return "", hex.EncodeToString([]byte(raw))
}

func (vm *mobileVM) startWorker(mode, raw string) (string, error) {
	var values []any
	if len(raw) > 16384 || json.Unmarshal([]byte(raw), &values) != nil || len(values) < 1 || len(values) > 64 || (mode != "run" && mode != "spawn") {
		return "", errMobile
	}
	args := make([]string, len(values))
	for i, value := range values {
		arg, ok := value.(string)
		if !ok || strings.IndexByte(arg, 0) >= 0 {
			return "", errMobile
		}
		args[i] = arg
	}
	name := strings.TrimPrefix(strings.TrimPrefix(args[0], "/package/"), "./")
	if _, err := safeIOSPackagePath(name); err != nil || strings.HasPrefix(name, "-") || len(name) > 1024 {
		return "", errMobile
	}
	w, err := vm.reserveWorker(mode == "spawn")
	if err != nil {
		return "", err
	}
	started := false
	defer func() {
		if !started {
			w.release()
		}
	}()
	src, err := vm.workerSource(name)
	if err != nil {
		return "", err
	}
	args[0] = "/package/" + name
	argv, _ := json.Marshal(append([]string{"node"}, args...))
	w.argv = string(argv)
	ctx, cancel := context.WithTimeout(w.ctx, 3*time.Second)
	defer cancel()
	stop := context.AfterFunc(vm.ctx, cancel)
	defer stop()
	child, err := mobileLoadWorker(ctx, src, vm.file, vm.bundleRoot, w)
	if w.overflow {
		return "", errIOSWorkerOverflow
	}
	if err != nil && !w.exited {
		return "", err
	}
	if w.exited && err == nil {
		return "", errMobile
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	result := iosWorkerResult{Status: w.status}
	result.Stdout, result.StdoutHex = iosWorkerOutput(w.stdout.String())
	result.Stderr, result.StderrHex = iosWorkerOutput(w.stderr.String())
	if !w.exited && w.listener != "" && w.status == 0 {
		mobileHTTPServers.Lock()
		server := mobileHTTPServers.byID[w.listener]
		mobileHTTPServers.Unlock()
		if server == nil {
			return "", errMobile
		}
		result.Handle = w.id
		result.Access = server.access
		result.Port = server.listener.Addr().(*net.TCPAddr).Port
		started = true
		go w.serve(child, server)
	}
	data, err := json.Marshal(result)
	return string(data), err
}

func (w *iosWorker) serve(child *mobileVM, server *mobileHTTPServer) {
	defer w.release()
	defer func() { _ = recover() }()
	for {
		select {
		case <-w.ctx.Done():
			return
		case <-server.closed:
			return
		case event := <-server.requests:
			if w.ctx.Err() != nil {
				return
			}
			data, err := json.Marshal(event)
			if err != nil {
				return
			}
			ctx, cancel := context.WithTimeout(w.ctx, 5*time.Second)
			err = child.call(ctx, "workerHTTP", map[string]string{"server": w.listener, "raw": string(data)}, nil)
			cancel()
			if err != nil || w.overflow || w.status != 0 {
				_ = mobileHTTPRespond(w.listener, event.ID, mobileHTTPReply{Status: 500, Body: "Service failed"})
				return
			}
			w.stdout.Reset()
			w.stderr.Reset()
		}
	}
}
