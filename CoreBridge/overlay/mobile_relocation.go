package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/yetone/magpie/internal/settings"
)

func iosContainerBase(base string) bool {
	const suffix = "/Library/Application Support/Magpie/config/magpie/ios-plugins"
	home, ok := strings.CutSuffix(base, suffix)
	if !ok || !strings.HasSuffix(filepath.Dir(home), "/Containers/Data/Application") {
		return false
	}
	id := filepath.Base(home)
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	return err == nil && len(raw) == 16
}

func iosScriptName(name string) bool {
	if len(name) > 128 || strings.ContainsAny(name, "\\:") || strings.IndexFunc(name, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return false
	}
	if MobileKind(name) != "" {
		return true
	}
	for _, suffix := range []string{".middleware.js", ".middleware.mjs", ".gateway.js", ".gateway.mjs"} {
		if stem, ok := strings.CutSuffix(strings.ToLower(name), suffix); ok && strings.TrimSpace(stem) != "" {
			return true
		}
	}
	return false
}

func iosCurrentBundle(spec string) string {
	path := strings.TrimPrefix(spec, "file://")
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return spec
	}
	dir, name := filepath.Dir(path), filepath.Base(path)
	base := filepath.Join(settings.Dir(), "ios-plugins")
	if dir == base || filepath.Dir(dir) == base {
		return spec
	}
	script := iosScriptName(name)
	old := dir
	if script {
		old = filepath.Dir(dir)
	}
	if !iosContainerBase(old) || !iosContainerBase(base) {
		return spec
	}
	info, err := os.Lstat(base)
	if err != nil || !info.IsDir() {
		return spec
	}
	if !script {
		target := filepath.Join(base, name)
		if _, ok := iosPackageManifestName(target); ok {
			return target
		}
		return spec
	}
	digest := filepath.Base(dir)
	if len(digest) != 64 || strings.ToLower(digest) != digest {
		return spec
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return spec
	}
	folder := filepath.Join(base, digest)
	if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
		return spec
	}
	target := filepath.Join(folder, name)
	limit := int64(mobileLimit)
	if MobileKind(name) != "" {
		limit *= 2
	}
	file, err := os.Lstat(target)
	if err != nil || !mobileDataRegular(file) || file.Size() < 1 || file.Size() > limit {
		return spec
	}
	body, err := os.ReadFile(target)
	if err != nil {
		return spec
	}
	hash := sha256.Sum256(body)
	if hex.EncodeToString(hash[:]) != digest {
		return spec
	}
	return target
}

func iosRelocateList(l *List) {
	moved := make(map[string]string)
	for i, e := range l.Plugins {
		if !IsPath(e.Spec) {
			continue
		}
		if current := iosCurrentBundle(e.Spec); current != e.Spec {
			moved[e.Spec] = current
			l.Plugins[i].Spec = current
		}
	}
	for id, spec := range l.Prefer {
		if current, ok := moved[spec]; ok {
			l.Prefer[id] = current
		}
	}
	for i, x := range l.Left {
		if IsPath(x.Package) {
			l.Left[i].Package = iosCurrentBundle(x.Package)
		}
	}
}

const iosFingerprintPackage = "@magpie-community/page-fingerprint"

func (m *iosNPMRegistryMap) relocate() {
	verified := m.Fingerprint != "" && m.Fingerprint == m.Packages[iosFingerprintPackage]
	for name, path := range m.Packages {
		if current := iosCurrentBundle(path); current != path && iosPackageRootName(current) == name && name != "" {
			m.Packages[name] = current
		}
	}
	for spec, path := range m.Specs {
		if current := iosCurrentBundle(path); current != path && iosPackageRootName(current) != "" {
			m.Specs[spec] = current
		}
	}
	m.Fingerprint = ""
	if verified {
		m.Fingerprint = m.Packages[iosFingerprintPackage]
	}
}
