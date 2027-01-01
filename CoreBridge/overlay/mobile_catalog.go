package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/yetone/magpie/internal/lastgood"
	"github.com/yetone/magpie/internal/steady"
	"golang.org/x/sys/unix"
)

func iosReadPluginList(path string, _ lastgood.Valid) ([]byte, error) {
	data, err := steady.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if _, backupErr := os.Stat(lastgood.Bak(path)); !errors.Is(backupErr, os.ErrNotExist) {
			return nil, ErrListUnreadable
		}
	}
	return data, err
}

type iosRegistryReader struct {
	mu    sync.Mutex
	path  string
	raw   []byte
	value iosNPMRegistryMap
}

var iosRegistry iosRegistryReader

func readIOSRegistry() (iosNPMRegistryMap, error) {
	return iosRegistry.read(iosNPMRegistryPath())
}

func (r *iosRegistryReader) read(path string) (iosNPMRegistryMap, error) {
	var mapping iosNPMRegistryMap
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return mapping, nil
	}
	if err != nil {
		return mapping, err
	}
	buffer := iosTakeCatalogBuffer()
	defer buffer.release()
	n, err := io.ReadFull(file, buffer[:])
	raw := buffer[:n]
	if err == nil {
		var rest []byte
		rest, err = io.ReadAll(file)
		raw = append(raw, rest...)
	} else if err == io.ErrUnexpectedEOF || err == io.EOF {
		err = nil
	}
	file.Close()
	if err != nil {
		return mapping, err
	}
	return r.decode(path, raw)
}

func (r *iosRegistryReader) readAt(ctx context.Context, base string, dir int) (iosNPMRegistryMap, error) {
	entry := &iosCatalogDirectory{base: base, fd: dir}
	defer entry.closeRegistry()
	return r.readDirectory(ctx, entry)
}

const iosRegistryFile = "npm-packages.json"

func (entry *iosCatalogDirectory) openRegistry() error {
	if entry.registry != nil {
		var current unix.Stat_t
		if unix.Fstatat(entry.fd, iosRegistryFile, &current, unix.AT_SYMLINK_NOFOLLOW) == nil &&
			iosSameCatalogNode(current, entry.registry.stat) && current.Size == entry.registry.stat.Size {
			return nil
		}
		entry.closeRegistry()
	}
	fd, err := unix.Openat(entry.fd, iosRegistryFile, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK|unix.O_NOCTTY, 0)
	if err != nil {
		return err
	}
	file := &iosCatalogFile{fd: fd}
	if err := unix.Fstat(fd, &file.stat); err != nil {
		unix.Close(fd)
		return err
	}
	if file.stat.Mode&unix.S_IFMT != unix.S_IFREG || file.stat.Size <= 0 {
		unix.Close(fd)
		return errors.New("invalid registry file")
	}
	entry.registry = file
	return nil
}

func (r *iosRegistryReader) readDirectory(ctx context.Context, entry *iosCatalogDirectory) (iosNPMRegistryMap, error) {
	var empty iosNPMRegistryMap
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if err := entry.openRegistry(); err != nil {
		if err == unix.ENOENT {
			return empty, nil
		}
		return empty, err
	}
	buffer := iosTakeCatalogBuffer()
	defer buffer.release()
	raw, err := iosReadCatalogFile(ctx, entry.registry.fd, entry.registry.stat.Size, buffer[:])
	if err != nil {
		entry.closeRegistry()
		return empty, err
	}
	return r.decode(entry.base+"/"+iosRegistryFile, raw)
}

func iosReadCatalogFile(ctx context.Context, fd int, size int64, scratch []byte) ([]byte, error) {
	if size <= 0 {
		return nil, io.ErrUnexpectedEOF
	}
	data := scratch[:cap(scratch)]
	if size >= int64(len(data)) && size <= 2<<20 {
		data = make([]byte, int(size)+1)
	}
	used := 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if used == len(data) {
			data = append(data, 0)
			data = data[:cap(data)]
		}
		remaining := size - int64(used)
		dst := data[used:]
		if remaining < int64(len(dst)) {
			dst = dst[:remaining+1]
		}
		n, err := unix.Pread(fd, dst, int64(used))
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		if int64(n) > remaining || n == 0 && remaining != 0 {
			return nil, io.ErrUnexpectedEOF
		}
		if n == 0 {
			return data[:used], ctx.Err()
		}
		used += n
	}
}

func (r *iosRegistryReader) decode(path string, raw []byte) (iosNPMRegistryMap, error) {
	var mapping iosNPMRegistryMap
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.path == path && r.raw != nil && bytes.Equal(raw, r.raw) {
		return r.value, nil
	}
	if fast, ok := iosPlainRegistry(raw); ok {
		mapping = fast
	} else if json.Unmarshal(raw, &mapping) != nil || mapping.Packages == nil {
		return iosNPMRegistryMap{}, errors.New("iOS package registry is corrupt")
	}
	if len(raw) <= 2<<20 {
		r.path, r.raw, r.value = path, append(r.raw[:0], raw...), mapping
	}
	return mapping, nil
}

type iosRegistryJSON string

func (s *iosRegistryJSON) take(c byte) bool {
	for len(*s) != 0 {
		switch (*s)[0] {
		case ' ', '\r', '\n', '\t':
			*s = (*s)[1:]
		default:
			if (*s)[0] != c {
				return false
			}
			*s = (*s)[1:]
			return true
		}
	}
	return false
}

func (s *iosRegistryJSON) text() (string, bool) {
	if !s.take('"') {
		return "", false
	}
	raw := string(*s)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '"' {
			*s = (*s)[i+1:]
			return raw[:i], true
		}
		if c < 32 || c == '\\' {
			break
		}
	}
	return "", false
}

func (s *iosRegistryJSON) entries() (map[string]string, bool) {
	if !s.take('{') {
		return nil, false
	}
	head, _, ok := strings.Cut(string(*s), "}")
	if !ok {
		return nil, false
	}
	entries := make(map[string]string, min(4096, strings.Count(head, `"`)/4))
	if s.take('}') {
		return entries, true
	}
	for {
		name, ok := s.text()
		if !ok || !s.take(':') {
			return nil, false
		}
		path, ok := s.text()
		if !ok {
			return nil, false
		}
		entries[name] = path
		if !s.take(',') {
			return entries, s.take('}')
		}
	}
}

func iosPlainRegistry(raw []byte) (iosNPMRegistryMap, bool) {
	var mapping iosNPMRegistryMap
	if len(raw) > 2<<20 || !utf8.Valid(raw) {
		return mapping, false
	}
	s := iosRegistryJSON(raw)
	if !s.take('{') {
		return mapping, false
	}
	for {
		name, ok := s.text()
		if !ok || !s.take(':') {
			return mapping, false
		}
		switch name {
		case "fingerprint":
			mapping.Fingerprint, ok = s.text()
		case "packages":
			if mapping.Packages != nil {
				return mapping, false
			}
			mapping.Packages, ok = s.entries()
		case "specs":
			if mapping.Specs != nil {
				return mapping, false
			}
			mapping.Specs, ok = s.entries()
		case "commits":
			if mapping.Commits != nil {
				return mapping, false
			}
			mapping.Commits, ok = s.entries()
		default:
			return mapping, false
		}
		if !ok {
			return mapping, false
		}
		if !s.take(',') {
			break
		}
	}
	return mapping, mapping.Packages != nil && s.take('}') && strings.Trim(string(s), " \t\n\r") == ""
}

func iosSimpleGitSpec(spec string) bool {
	repo, ref, hasRef := strings.Cut(spec, "#")
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || hasRef && ref == "" {
		return false
	}
	for _, part := range []string{owner, name, ref} {
		for i, c := range part {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
				continue
			}
			if i == 0 || c != '-' && c != '.' && c != '_' {
				return false
			}
		}
	}
	return true
}

func iosCatalogIsPath(spec string) bool {
	if spec == "" || spec[0] == '@' {
		return false
	}
	if spec[0] == '/' || spec[0] == '.' || spec[0] == '\\' || strings.HasPrefix(spec, "file://") {
		return true
	}
	return len(spec) >= 3 && spec[1] == ':' && IsPath(spec)
}

func (m iosNPMRegistryMap) lookup(spec string) (bool, string, string) {
	git := !strings.HasPrefix(spec, "@") && strings.ContainsAny(spec, "/:") && (iosSimpleGitSpec(spec) || IsGit(spec))
	name := ""
	root := m.Specs[spec]
	if !git {
		name = spec
		if at := strings.LastIndexByte(spec, '@'); at > 0 && !iosCatalogIsPath(spec) {
			name = spec[:at]
		}
		if root == "" {
			root = m.Packages[name]
		}
	}
	return git, name, root
}

func (m iosNPMRegistryMap) resolve(spec string) (string, string) {
	git, name, root := m.lookup(spec)
	if root != "" {
		base := iosPackageBase()
		if !strings.HasPrefix(root, base+string(os.PathSeparator)) {
			root = iosCurrentBundle(root)
		}
		if pkg, _ := iosPackageManifestAt(base, root); pkg != "" && (git || name == pkg) {
			return root, pkg
		}
	}
	return "", ""
}

func (m iosNPMRegistryMap) resolveInRoot(spec, base string, directory *os.Root) (string, string) {
	git, name, root := m.lookup(spec)
	if root != "" {
		if !strings.HasPrefix(root, base+string(os.PathSeparator)) {
			root = iosCurrentBundle(root)
		}
		if pkg, ok := iosPackageManifestAtRoot(base, root, directory); ok && (git || name == pkg) {
			return root, pkg
		}
	}
	return "", ""
}

func iosOpenPackageRoot(base string) (*os.Root, bool) {
	if !filepath.IsAbs(base) {
		return nil, false
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, false
	}
	directory, err := os.OpenRoot(base)
	if err != nil {
		return nil, false
	}
	opened, err := directory.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		directory.Close()
		return nil, false
	}
	return directory, true
}

func iosPackageManifestAtRoot(base, root string, directory *os.Root) (string, bool) {
	suffix, ok := strings.CutPrefix(root, base)
	if !ok || !filepath.IsAbs(base) || directory == nil {
		return "", false
	}
	digest, ok := strings.CutPrefix(suffix, string(os.PathSeparator)+"bundle-")
	if !ok || len(digest) != 64 {
		return "", false
	}
	for _, value := range digest {
		if !(value >= '0' && value <= '9' || value >= 'a' && value <= 'f') {
			return "", false
		}
	}
	packagePath := "bundle-" + digest
	rootInfo, err := directory.Lstat(packagePath)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", false
	}
	manifestPath := filepath.Join(packagePath, "package.json")
	manifestInfo, err := directory.Lstat(manifestPath)
	if err != nil || !manifestInfo.Mode().IsRegular() || manifestInfo.Size() > 1<<20 {
		return "", false
	}
	manifestFile, err := directory.Open(manifestPath)
	if err != nil {
		return "", false
	}
	data, err := io.ReadAll(manifestFile)
	manifestFile.Close()
	if err != nil {
		return "", false
	}
	var manifest *struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(data, &manifest) != nil || manifest == nil {
		return "", false
	}
	return manifest.Name, true
}

const iosCatalogDirectoryFlags = unix.O_RDONLY | unix.O_CLOEXEC | unix.O_DIRECTORY | unix.O_NOFOLLOW

type iosCatalogBuffer [32768]byte

var iosCatalogBuffers = make(chan *iosCatalogBuffer, 4)

func iosTakeCatalogBuffer() *iosCatalogBuffer {
	select {
	case b := <-iosCatalogBuffers:
		return b
	default:
		return new(iosCatalogBuffer)
	}
}

func (b *iosCatalogBuffer) release() {
	select {
	case iosCatalogBuffers <- b:
	default:
	}
}

var iosCatalogNoFollowAny int

func iosOpenCatalogManifest(ctx context.Context, directory int, name string) (int, error) {
	const flags = unix.O_RDONLY | unix.O_CLOEXEC | unix.O_NONBLOCK | unix.O_NOCTTY
	if iosCatalogNoFollowAny != 0 {
		fd, err := unix.Openat(directory, name+"/package.json", flags|iosCatalogNoFollowAny, 0)
		if err != unix.EINVAL && err != unix.ENOTSUP {
			return fd, err
		}
	}
	pkg, err := unix.Openat(directory, name, iosCatalogDirectoryFlags, 0)
	if err != nil {
		return -1, err
	}
	defer unix.Close(pkg)
	if err := ctx.Err(); err != nil {
		return -1, err
	}
	return unix.Openat(pkg, "package.json", flags|unix.O_NOFOLLOW, 0)
}

func iosPackageManifestAtRootContext(ctx context.Context, base, root string, directory int) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	suffix, ok := strings.CutPrefix(root, base)
	if !ok || !strings.HasPrefix(suffix, "/bundle-") || len(suffix) != len("/bundle-")+64 || directory < 0 {
		return "", false, nil
	}
	for _, value := range suffix[len("/bundle-"):] {
		if !(value >= '0' && value <= '9' || value >= 'a' && value <= 'f') {
			return "", false, nil
		}
	}
	fd, err := iosOpenCatalogManifest(ctx, directory, suffix[1:])
	if err != nil {
		return "", false, ctx.Err()
	}
	defer unix.Close(fd)
	var stat unix.Stat_t
	if unix.Fstat(fd, &stat) != nil || stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Size <= 0 || stat.Size > 1<<20 {
		return "", false, ctx.Err()
	}
	buffer := iosTakeCatalogBuffer()
	defer buffer.release()
	data, err := iosReadCatalogFile(ctx, fd, stat.Size, buffer[:])
	if err != nil {
		return "", false, ctx.Err()
	}
	name := iosCatalogManifestName(data)
	return name, name != "", ctx.Err()
}

var iosDecodedManifests = struct {
	sync.RWMutex
	entries map[string]string
	keys    [32]string
	next    int
}{entries: make(map[string]string)}

func iosCatalogManifestName(data []byte) string {
	eligible := len(data) <= 8192
	if eligible {
		iosDecodedManifests.RLock()
		name := iosDecodedManifests.entries[string(data)]
		iosDecodedManifests.RUnlock()
		if name != "" {
			return name
		}
	}
	var manifest struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(data, &manifest) != nil || manifest.Name == "" {
		return ""
	}
	if eligible {
		cache := &iosDecodedManifests
		cache.Lock()
		if cache.entries[string(data)] == "" {
			delete(cache.entries, cache.keys[cache.next])
			key := string(data)
			cache.entries[key] = manifest.Name
			cache.keys[cache.next] = key
			cache.next = (cache.next + 1) % len(cache.keys)
		}
		cache.Unlock()
	}
	return manifest.Name
}

func (m iosNPMRegistryMap) resolveInRootContext(ctx context.Context, spec, base string, directory int) (string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	git, name, root := m.lookup(spec)
	if root != "" {
		if !strings.HasPrefix(root, base+string(os.PathSeparator)) {
			root = iosCurrentBundle(root)
		}
		if err := ctx.Err(); err != nil {
			return "", "", err
		}
		pkg, ok, err := iosPackageManifestAtRootContext(ctx, base, root, directory)
		if err != nil {
			return "", "", err
		}
		if ok && (git || name == pkg) {
			return root, pkg, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	return "", "", nil
}

type IOSCatalog struct {
	Entries    []Entry
	mapping    iosNPMRegistryMap
	loaded     bool
	failure    error
	Incomplete bool
}

func IOSActiveCatalog() (*IOSCatalog, error) {
	list, err := readList()
	if err != nil {
		return &IOSCatalog{}, err
	}
	enabled := make([]Entry, 0, len(list.Plugins))
	for _, entry := range list.Plugins {
		if !entry.Off {
			entry.Options = cloneMap(entry.Options)
			enabled = append(enabled, entry)
		}
	}
	return &IOSCatalog{Entries: enabled}, nil
}

func (c *IOSCatalog) Resolve(spec string) string {
	if IsPath(spec) {
		root := Target(spec)
		if info, err := os.Lstat(root); err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() && !info.Mode().IsRegular() {
			c.Incomplete = true
			return ""
		}
		return root
	}
	if !c.loaded {
		c.mapping, c.failure = readIOSRegistry()
		c.loaded = true
	}
	root, _ := c.mapping.resolve(spec)
	if root == "" {
		c.Incomplete = true
	}
	return root
}

type iosCatalogFile struct {
	fd   int
	stat unix.Stat_t
}

type iosCatalogDirectory struct {
	base     string
	fd       int
	stat     unix.Stat_t
	registry *iosCatalogFile
}

func iosSameCatalogNode(a, b unix.Stat_t) bool {
	return a.Dev == b.Dev && a.Ino == b.Ino && a.Mode == b.Mode && a.Uid == b.Uid && a.Gid == b.Gid && a.Ctim == b.Ctim
}

func (entry *iosCatalogDirectory) closeRegistry() {
	if entry.registry != nil {
		unix.Close(entry.registry.fd)
		entry.registry = nil
	}
}

func (entry *iosCatalogDirectory) dispose() {
	entry.closeRegistry()
	unix.Close(entry.fd)
}

var iosIdleDirectory struct {
	sync.Mutex
	entry *iosCatalogDirectory
	timer *time.Timer
}

func iosTakeDirectory(base string) *iosCatalogDirectory {
	pool := &iosIdleDirectory
	pool.Lock()
	entry := pool.entry
	pool.entry = nil
	pool.Unlock()
	if entry != nil {
		var stat unix.Stat_t
		if entry.base == base && unix.Lstat(base, &stat) == nil && iosSameCatalogNode(stat, entry.stat) {
			return entry
		}
		entry.dispose()
	}
	fd, err := unix.Open(base, iosCatalogDirectoryFlags, 0)
	if err != nil {
		return nil
	}
	entry = &iosCatalogDirectory{base: base, fd: fd}
	if unix.Fstat(fd, &entry.stat) != nil || entry.stat.Mode&unix.S_IFMT != unix.S_IFDIR {
		unix.Close(fd)
		return nil
	}
	return entry
}

func (entry *iosCatalogDirectory) release() {
	pool := &iosIdleDirectory
	pool.Lock()
	if pool.entry != nil {
		pool.Unlock()
		entry.dispose()
		return
	}
	pool.entry = entry
	if pool.timer == nil {
		pool.timer = time.AfterFunc(5*time.Second, func() {
			pool.Lock()
			idle := pool.entry
			pool.entry = nil
			pool.timer = nil
			pool.Unlock()
			if idle != nil {
				idle.dispose()
			}
		})
	}
	pool.Unlock()
}

type iosCatalogResolver struct {
	handle        *iosCatalogDirectory
	ctx           context.Context
	catalog       *IOSCatalog
	base          string
	directory     int
	rootAttempted bool
}

func newIOSCatalogResolver(ctx context.Context, catalog *IOSCatalog) *iosCatalogResolver {
	return &iosCatalogResolver{ctx: ctx, catalog: catalog, directory: -1}
}

func (r *iosCatalogResolver) close() {
	if r.handle != nil {
		r.handle.release()
		r.handle = nil
		r.directory = -1
	}
}

func (r *iosCatalogResolver) resolve(entry Entry) (string, error) {
	if err := r.ctx.Err(); err != nil {
		return "", err
	}
	if entry.Off {
		return "", nil
	}
	if iosCatalogIsPath(entry.Spec) {
		root := Target(entry.Spec)
		info, err := os.Lstat(root)
		if ctxErr := r.ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() && !info.Mode().IsRegular() {
			r.catalog.Incomplete = true
			return "", nil
		}
		return root, nil
	}
	if r.catalog.failure != nil {
		r.catalog.Incomplete = true
		return "", nil
	}
	if !r.rootAttempted {
		if err := r.ctx.Err(); err != nil {
			return "", err
		}
		if r.base == "" {
			r.base = iosPackageBase()
		}
		r.rootAttempted = true
		if filepath.IsAbs(r.base) {
			r.handle = iosTakeDirectory(r.base)
			if r.handle != nil {
				r.directory = r.handle.fd
			}
		}
		if err := r.ctx.Err(); err != nil {
			return "", err
		}
	}
	if r.directory < 0 {
		r.catalog.Incomplete = true
		return "", nil
	}
	if !r.catalog.loaded {
		mapping, readErr := iosRegistry.readDirectory(r.ctx, r.handle)
		if err := r.ctx.Err(); err != nil {
			return "", err
		}
		r.catalog.mapping, r.catalog.failure = mapping, readErr
		r.catalog.loaded = true
		if readErr != nil {
			r.catalog.Incomplete = true
			return "", nil
		}
	}
	root, _, err := r.catalog.mapping.resolveInRootContext(r.ctx, entry.Spec, r.base, r.directory)
	if err != nil {
		return "", err
	}
	if root == "" {
		r.catalog.Incomplete = true
	}
	return root, nil
}

func (c *IOSCatalog) ResolveSpecContext(ctx context.Context, spec string) (Entry, string, bool, error) {
	resolver := newIOSCatalogResolver(ctx, c)
	defer resolver.close()
	for _, entry := range c.Entries {
		if err := ctx.Err(); err != nil {
			return Entry{}, "", false, err
		}
		if entry.Spec != spec {
			continue
		}
		root, err := resolver.resolve(entry)
		if err != nil {
			return Entry{}, "", false, err
		}
		return entry, root, true, nil
	}
	if err := ctx.Err(); err != nil {
		return Entry{}, "", false, err
	}
	return Entry{}, "", false, nil
}

func (c *IOSCatalog) ResolveEntriesContext(ctx context.Context, entries []Entry) (map[string]string, error) {
	roots := make(map[string]string, len(entries))
	resolver := newIOSCatalogResolver(ctx, c)
	defer resolver.close()
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		root, err := resolver.resolve(entry)
		if err != nil {
			return nil, err
		}
		if root != "" {
			roots[entry.Spec] = root
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return roots, nil
}

func (c *IOSCatalog) ResolveEntries(entries []Entry) map[string]string {
	roots := make(map[string]string, len(entries))
	packages := 0
	for _, entry := range entries {
		if !entry.Off && !IsPath(entry.Spec) {
			packages++
		}
	}
	if packages <= 1 {
		for _, entry := range entries {
			if entry.Off {
				continue
			}
			if root := c.Resolve(entry.Spec); root != "" {
				roots[entry.Spec] = root
			}
		}
		return roots
	}
	base := ""
	var directory *os.Root
	rootAttempted := false
	defer func() {
		if directory != nil {
			directory.Close()
		}
	}()
	for _, entry := range entries {
		if entry.Off {
			continue
		}
		if IsPath(entry.Spec) {
			if root := c.Resolve(entry.Spec); root != "" {
				roots[entry.Spec] = root
			}
			continue
		}
		if !c.loaded {
			c.mapping, c.failure = readIOSRegistry()
			c.loaded = true
		}
		if c.failure != nil {
			c.Incomplete = true
			continue
		}
		if !rootAttempted {
			base = iosPackageBase()
			directory, _ = iosOpenPackageRoot(base)
			rootAttempted = true
		}
		if directory == nil {
			c.Incomplete = true
			continue
		}
		root, _ := c.mapping.resolveInRoot(entry.Spec, base, directory)
		if root == "" {
			c.Incomplete = true
			continue
		}
		roots[entry.Spec] = root
	}
	return roots
}

func IOSWindowPackages(entries []Entry) (map[string]string, error) {
	catalog := IOSCatalog{}
	roots := catalog.ResolveEntries(entries)
	if catalog.failure != nil {
		return nil, catalog.failure
	}
	return roots, nil
}
