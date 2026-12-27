package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func iosStorageDigest(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func iosStorageHex(id string) bool {
	if len(id) != 64 || strings.ToLower(id) != id {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func iosCheckedRoot(path string) (*os.Root, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
		return nil, syscall.EACCES
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, syscall.EACCES
	}
	r, err := os.OpenRoot(path)
	return iosCheckOpened(r, info, err)
}

func iosCheckOpened(root *os.Root, expected os.FileInfo, err error) (*os.Root, error) {
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(info, expected) {
		root.Close()
		return nil, syscall.EACCES
	}
	return root, nil
}

func iosChildDir(parent *os.Root, name string, create bool) (*os.Root, error) {
	if !filepath.IsLocal(name) || name == "." || filepath.Base(name) != name {
		return nil, syscall.EACCES
	}
	info, err := parent.Lstat(name)
	if create && errors.Is(err, os.ErrNotExist) {
		if err = parent.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		info, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, syscall.EACCES
	}
	r, err := parent.OpenRoot(name)
	return iosCheckOpened(r, info, err)
}

func iosStorageBase(env, path string) (*os.Root, error) {
	anchor := os.Getenv(env)
	rel, err := filepath.Rel(anchor, path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, syscall.EACCES
	}
	r, err := iosCheckedRoot(anchor)
	if err != nil || rel == "." {
		return r, err
	}
	for _, name := range strings.Split(rel, string(filepath.Separator)) {
		child, e := iosChildDir(r, name, false)
		r.Close()
		if e != nil {
			return nil, e
		}
		r = child
	}
	return r, nil
}

func iosDataFolder(key string) string { return "data-" + iosStorageDigest(key) }

func iosOpenData(parent *os.Root, key, legacy string) (*os.Root, error) {
	name := iosDataFolder(key)
	r, err := iosChildDir(parent, name, false)
	if !errors.Is(err, os.ErrNotExist) {
		return r, err
	}
	if legacy != "" && legacy != key {
		old := iosDataFolder(legacy)
		info, err := parent.Lstat(old)
		switch {
		case err == nil:
			if !info.IsDir() {
				return nil, syscall.EACCES
			}
			if err := parent.Rename(old, name); err != nil {
				return nil, err
			}
		case !errors.Is(err, os.ErrNotExist):
			return nil, err
		}
	}
	return iosChildDir(parent, name, true)
}

func IOSWithFingerprintData(bundleRoot string, work func(*os.Root) error) error {
	mobileStorage.Lock()
	defer mobileStorage.Unlock()
	base, err := iosStorageBase("XDG_CONFIG_HOME", iosPackageBase())
	if err != nil {
		return err
	}
	defer base.Close()
	if !IOSFingerprintVerified(bundleRoot) {
		return syscall.EACCES
	}
	name := iosPackageRootName(bundleRoot)
	root, err := iosOpenData(base, "package:"+name, filepath.Base(bundleRoot))
	if err != nil {
		return err
	}
	defer root.Close()
	return work(root)
}

type IOSStorageSize struct {
	Bytes int64  `json:"bytes"`
	Files int64  `json:"files"`
	Error string `json:"error,omitempty"`
}

func (s *IOSStorageSize) failed(err error) {
	if err == nil || s.Error != "" {
		return
	}
	switch {
	case errors.Is(err, syscall.EBUSY):
		s.Error = "数据正在使用，请稍后重试。"
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		s.Error = "路径或访问权限异常，部分数据无法处理。"
	default:
		s.Error = "未能处理所有文件，请刷新后重试。"
	}
}

func iosStorageChildren(root *os.Root) ([]string, error) {
	d, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer d.Close()
	const limit = 65536
	names, err := d.Readdirnames(limit + 1)
	if err == io.EOF {
		err = nil
	}
	if len(names) > limit {
		return nil, syscall.EFBIG
	}
	return names, err
}

func iosStorageTree(root *os.Root, size *IOSStorageSize, depth int, clear bool, budget *int) {
	if depth > 32 {
		size.failed(syscall.EFBIG)
		return
	}
	names, err := iosStorageChildren(root)
	if err != nil {
		size.failed(err)
		return
	}
	*budget -= len(names)
	if *budget < 0 {
		size.failed(syscall.EFBIG)
		return
	}
	for _, name := range names {
		info, err := root.Lstat(name)
		if err != nil {
			size.failed(err)
			continue
		}
		switch {
		case info.IsDir():
			child, err := iosChildDir(root, name, false)
			if err != nil {
				size.failed(err)
				continue
			}
			iosStorageTree(child, size, depth+1, clear, budget)
			child.Close()
		case mobileDataRegular(info):
			size.Bytes += info.Size()
			size.Files++
		default:
			size.failed(syscall.EACCES)
			continue
		}
		if clear && size.Error == "" {
			size.failed(iosRemoveObserved(root, name, info))
		}
	}
}

func iosRemoveObserved(parent *os.Root, name string, info os.FileInfo) error {
	current, err := parent.Lstat(name)
	if err != nil {
		return err
	}
	if !os.SameFile(info, current) || (!current.IsDir() && !mobileDataRegular(current)) {
		return syscall.EBUSY
	}
	return parent.Remove(name)
}
