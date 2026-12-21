package plugin

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/yetone/magpie/internal/appdir"
)

type IOSPluginStorage struct {
	IOSStorageSize
	ID        string `json:"id"`
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Enabled   bool   `json:"enabled"`
	dirs      map[string]bool
}

type IOSStorageReport struct {
	Version int                 `json:"version"`
	Cache   IOSStorageSize      `json:"cache"`
	Plugins []*IOSPluginStorage `json:"plugins"`
	Error   string              `json:"error,omitempty"`
}

func iosFingerprintPackageName(name string) bool {
	return name == iosFingerprintPackage || name == "magpie-fingerprint"
}

func iosBundleStorageKey(root, name string) string {
	if name == "" {
		return filepath.Base(root)
	}
	if iosFingerprintPackageName(name) && !IOSFingerprintVerified(root) {
		return filepath.Base(root)
	}
	return "package:" + name
}

func iosStorageEntry(e Entry, mapping iosNPMRegistryMap) *IOSPluginStorage {
	row := &IOSPluginStorage{Installed: true, Enabled: !e.Off, dirs: map[string]bool{}}
	root, pkg := "", ""
	key := "spec:" + e.Spec
	row.Name = "已安装插件"
	if IsPath(e.Spec) {
		root = strings.TrimPrefix(e.Spec, "file://")
		rel, err := filepath.Rel(iosPackageBase(), root)
		if err != nil || !filepath.IsLocal(rel) || filepath.Clean(root) != root || rel == "." {
			row.ID, row.Error = iosStorageDigest(key), "无法验证此安装路径。"
			return row
		}
		key, row.Name = "local:"+rel, filepath.Base(root)
		parts := strings.Split(rel, string(filepath.Separator))
		if len(parts) == 2 && iosStorageHex(parts[0]) && iosScriptName(parts[1]) {
			row.dirs[filepath.Join(parts[0], iosDataFolder(parts[1]))] = true
			row.ID = iosStorageDigest(key)
			return row
		}
		var ok bool
		pkg, ok = iosPackageManifestName(root)
		if !ok {
			row.Error = "无法验证此插件包。"
		}
	} else {
		root, pkg = mapping.resolve(e.Spec)
		if !IsGit(e.Spec) {
			key, row.Name = "npm:"+Name(e.Spec), Name(e.Spec)
		}
		if root == "" {
			row.Error = "插件安装登记暂不可用。"
		}
	}
	row.ID = iosStorageDigest(key)
	if row.Error != "" {
		return row
	}
	if pkg != "" {
		row.Name = pkg
	}
	row.dirs[iosDataFolder(iosBundleStorageKey(root, pkg))] = true
	row.dirs[iosDataFolder(filepath.Base(root))] = true
	return row
}

func iosStorageRows(base *os.Root) ([]*IOSPluginStorage, error) {
	list, err := LoadNow()
	if err != nil {
		return nil, err
	}
	mapping, err := readIOSRegistry()
	if err != nil {
		return nil, err
	}
	rows := make([]*IOSPluginStorage, 0, len(list.Plugins))
	byID := map[string]*IOSPluginStorage{}
	owners := map[string][]*IOSPluginStorage{}
	for _, e := range list.Plugins {
		row := iosStorageEntry(e, mapping)
		if existing := byID[row.ID]; existing != nil {
			existing.Enabled = existing.Enabled || row.Enabled
			continue
		}
		byID[row.ID] = row
		rows = append(rows, row)
		for path := range row.dirs {
			owners[path] = append(owners[path], row)
		}
	}
	if base != nil {
		names, err := iosStorageChildren(base)
		if err != nil {
			return rows, err
		}
		for _, name := range names {
			if id, ok := strings.CutPrefix(name, "data-"); ok && iosStorageHex(id) && len(owners[name]) == 0 {
				rows = append(rows, &IOSPluginStorage{ID: iosStorageDigest("retained:" + name), Name: "保留的插件数据 · " + id[:12], dirs: map[string]bool{name: true}})
			}
			if !iosStorageHex(name) {
				continue
			}
			scripts, err := iosChildDir(base, name, false)
			if err != nil {
				return rows, err
			}
			children, err := iosStorageChildren(scripts)
			scripts.Close()
			if err != nil {
				return rows, err
			}
			present := map[string]bool{}
			for _, child := range children {
				present[child] = true
			}
			for _, child := range children {
				if !iosScriptName(child) {
					continue
				}
				folder := iosDataFolder(child)
				path := filepath.Join(name, folder)
				if present[folder] && len(owners[path]) == 0 {
					rows = append(rows, &IOSPluginStorage{ID: iosStorageDigest("local:" + filepath.Join(name, child)), Name: child, dirs: map[string]bool{path: true}})
				}
			}
		}
		for path, claimants := range owners {
			if len(claimants) < 2 {
				continue
			}
			if _, err := base.Lstat(path); errors.Is(err, os.ErrNotExist) {
				continue
			}
			for _, row := range claimants {
				delete(row.dirs, path)
				row.Error = "多个安装项共用同一数据分区。"
			}
			rows = append(rows, &IOSPluginStorage{ID: iosStorageDigest("shared:" + path), Name: "共享插件数据 · " + claimants[0].Name, IOSStorageSize: IOSStorageSize{Error: "多个安装项共用此分区，无法单独清理。"}, dirs: map[string]bool{path: true}})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Name != rows[j].Name {
			return rows[i].Name < rows[j].Name
		}
		return rows[i].ID < rows[j].ID
	})
	return rows, nil
}

func iosStorageInspect(base *os.Root, row *IOSPluginStorage, clear bool) {
	if base == nil {
		return
	}
	for path := range row.dirs {
		parent := base
		if dir := filepath.Dir(path); dir != "." {
			child, err := iosChildDir(base, dir, false)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				row.failed(err)
				continue
			}
			defer child.Close()
			parent = child
		}
		name := filepath.Base(path)
		root, err := iosChildDir(parent, name, false)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			row.failed(err)
			continue
		}
		info, err := root.Stat(".")
		if err == nil {
			budget := 65536
			iosStorageTree(root, &row.IOSStorageSize, 0, clear, &budget)
		}
		root.Close()
		row.failed(err)
		if clear && row.Error == "" {
			row.failed(iosRemoveObserved(parent, name, info))
		}
	}
}

func iosStoragePlugins(report *IOSStorageReport, clearID string) {
	iosNPMRegistryMu.Lock()
	defer iosNPMRegistryMu.Unlock()
	mobileStorage.Lock()
	defer mobileStorage.Unlock()
	base, err := iosStorageBase("XDG_CONFIG_HOME", iosPackageBase())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		report.Error = "插件数据根目录无法访问。"
		return
	}
	if base != nil {
		defer base.Close()
	}
	rows, err := iosStorageRows(base)
	if err != nil {
		report.Error = "无法完整核实插件数据归属。"
		clearID = ""
	}
	matched := false
	for _, row := range rows {
		iosStorageInspect(base, row, false)
		if clearID != "" && row.ID == clearID {
			matched = true
			if row.Error == "" {
				iosStorageInspect(base, row, true)
			}
			if row.Error != "" {
				report.Error = row.Error
			}
			row.Bytes, row.Files = 0, 0
			iosStorageInspect(base, row, false)
			if row.Files != 0 && report.Error == "" {
				report.Error = "清理后仍有文件，请刷新后重试。"
			}
		}
		if row.Installed || row.Files != 0 || row.Error != "" {
			report.Plugins = append(report.Plugins, row)
		}
	}
	if clearID != "" && !matched {
		report.Error = "此插件数据分区已变更，请刷新。"
	}
}

func IOSStorage(kind, id string) IOSStorageReport {
	report := IOSStorageReport{Version: 1, Plugins: []*IOSPluginStorage{}}
	clearCache := kind == "cache" && id == ""
	clearPlugin := kind == "plugin" && iosStorageHex(id)
	if !clearCache && !clearPlugin && (kind != "" || id != "") {
		report.Error = "无效的存储操作。"
	}
	report.Cache = iosStorageCache(clearCache)
	if clearCache && report.Cache.Error != "" {
		report.Error = report.Cache.Error
	}
	if !clearPlugin {
		id = ""
	}
	iosStoragePlugins(&report, id)
	return report
}

func iosStorageCache(clear bool) IOSStorageSize {
	var size IOSStorageSize
	root, err := iosStorageBase("XDG_CACHE_HOME", appdir.Cache())
	if errors.Is(err, os.ErrNotExist) {
		return size
	}
	if err != nil {
		size.failed(err)
		return size
	}
	defer root.Close()
	for _, item := range []struct {
		path string
		lock interface {
			TryLock() bool
			Unlock()
		}
	}{
		{marketCache(), &marketMu}, {npmCacheFile(), &npmMu}, {taggedCache(), &taggedMu},
	} {
		if !item.lock.TryLock() {
			size.failed(syscall.EBUSY)
			continue
		}
		func() {
			defer item.lock.Unlock()
			name := filepath.Base(item.path)
			info, err := root.Lstat(name)
			if errors.Is(err, os.ErrNotExist) {
				return
			}
			if err != nil {
				size.failed(err)
				return
			}
			if !mobileDataRegular(info) {
				size.failed(syscall.EACCES)
				return
			}
			if clear {
				size.failed(iosRemoveObserved(root, name, info))
				info, err = root.Lstat(name)
				if errors.Is(err, os.ErrNotExist) {
					return
				}
				if err != nil {
					size.failed(err)
					return
				}
				if !mobileDataRegular(info) {
					size.failed(syscall.EACCES)
					return
				}
			}
			size.Bytes += info.Size()
			size.Files++
		}()
	}
	return size
}
