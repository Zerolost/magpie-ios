package plugin

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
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

func (m iosNPMRegistryMap) resolve(spec string) (string, string) {
	git := IsGit(spec)
	name := ""
	root := m.Specs[spec]
	if !git {
		name = Name(spec)
		if root == "" {
			root = m.Packages[name]
		}
	}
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

func IOSWindowPackages(entries []Entry) (map[string]string, error) {
	c := IOSCatalog{}
	roots := make(map[string]string, len(entries))
	for _, e := range entries {
		if e.Off || IsPath(e.Spec) {
			continue
		}
		if root := c.Resolve(e.Spec); root != "" {
			roots[e.Spec] = root
		}
		if c.failure != nil {
			return nil, c.failure
		}
	}
	return roots, nil
}
