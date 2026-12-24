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

	"github.com/yetone/magpie/internal/lastgood"
	"github.com/yetone/magpie/internal/steady"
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
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return mapping, nil
	}
	if err != nil {
		return mapping, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.path == path && r.raw != nil && bytes.Equal(raw, r.raw) {
		return r.value, nil
	}
	if json.Unmarshal(raw, &mapping) != nil || mapping.Packages == nil {
		return iosNPMRegistryMap{}, errors.New("iOS package registry is corrupt")
	}
	if len(raw) <= 2<<20 {
		r.path, r.raw, r.value = path, raw, mapping
	}
	return mapping, nil
}

func (m iosNPMRegistryMap) lookup(spec string) (bool, string, string) {
	git := IsGit(spec)
	name := ""
	root := m.Specs[spec]
	if !git {
		name = Name(spec)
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

func iosOpenPackageRootContext(ctx context.Context, base string) (*os.Root, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if !filepath.IsAbs(base) {
		return nil, false, nil
	}
	info, err := os.Lstat(base)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, false, ctxErr
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, false, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	directory, err := os.OpenRoot(base)
	if ctxErr := ctx.Err(); ctxErr != nil {
		if directory != nil {
			directory.Close()
		}
		return nil, false, ctxErr
	}
	if err != nil {
		return nil, false, nil
	}
	opened, err := directory.Stat(".")
	if ctxErr := ctx.Err(); ctxErr != nil {
		directory.Close()
		return nil, false, ctxErr
	}
	if err != nil || !os.SameFile(info, opened) {
		directory.Close()
		return nil, false, nil
	}
	return directory, true, nil
}

func iosPackageManifestAtRootContext(ctx context.Context, base, root string, directory *os.Root) (string, bool, error) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	suffix, ok := strings.CutPrefix(root, base)
	if !ok || !filepath.IsAbs(base) || directory == nil {
		return "", false, nil
	}
	digest, ok := strings.CutPrefix(suffix, string(os.PathSeparator)+"bundle-")
	if !ok || len(digest) != 64 {
		return "", false, nil
	}
	for _, value := range digest {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		if !(value >= '0' && value <= '9' || value >= 'a' && value <= 'f') {
			return "", false, nil
		}
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	packagePath := "bundle-" + digest
	rootInfo, err := directory.Lstat(packagePath)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", false, ctxErr
	}
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return "", false, nil
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	manifestPath := filepath.Join(packagePath, "package.json")
	manifestInfo, err := directory.Lstat(manifestPath)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", false, ctxErr
	}
	if err != nil || !manifestInfo.Mode().IsRegular() || manifestInfo.Size() > 1<<20 {
		return "", false, nil
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	manifestFile, err := directory.Open(manifestPath)
	if ctxErr := ctx.Err(); ctxErr != nil {
		if manifestFile != nil {
			manifestFile.Close()
		}
		return "", false, ctxErr
	}
	if err != nil {
		return "", false, nil
	}
	data, err := io.ReadAll(manifestFile)
	manifestFile.Close()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", false, ctxErr
	}
	if err != nil {
		return "", false, nil
	}
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	var manifest *struct {
		Name string `json:"name"`
	}
	decodeErr := json.Unmarshal(data, &manifest)
	if err := ctx.Err(); err != nil {
		return "", false, err
	}
	if decodeErr != nil || manifest == nil {
		return "", false, nil
	}
	return manifest.Name, true, nil
}

func (m iosNPMRegistryMap) resolveInRootContext(ctx context.Context, spec, base string, directory *os.Root) (string, string, error) {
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

type iosCatalogResolver struct {
	ctx           context.Context
	catalog       *IOSCatalog
	base          string
	directory     *os.Root
	rootAttempted bool
}

func newIOSCatalogResolver(ctx context.Context, catalog *IOSCatalog) *iosCatalogResolver {
	return &iosCatalogResolver{ctx: ctx, catalog: catalog}
}

func (r *iosCatalogResolver) close() {
	if r.directory != nil {
		r.directory.Close()
		r.directory = nil
	}
}

func (r *iosCatalogResolver) resolve(entry Entry) (string, error) {
	if err := r.ctx.Err(); err != nil {
		return "", err
	}
	if entry.Off {
		return "", nil
	}
	if IsPath(entry.Spec) {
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
	if !r.catalog.loaded {
		if err := r.ctx.Err(); err != nil {
			return "", err
		}
		r.catalog.mapping, r.catalog.failure = readIOSRegistry()
		r.catalog.loaded = true
		if err := r.ctx.Err(); err != nil {
			return "", err
		}
	}
	if r.catalog.failure != nil {
		r.catalog.Incomplete = true
		return "", nil
	}
	if !r.rootAttempted {
		if err := r.ctx.Err(); err != nil {
			return "", err
		}
		r.base = iosPackageBase()
		r.rootAttempted = true
		r.directory, _, _ = iosOpenPackageRootContext(r.ctx, r.base)
		if err := r.ctx.Err(); err != nil {
			return "", err
		}
	}
	if r.directory == nil {
		r.catalog.Incomplete = true
		return "", nil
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
