package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func iosOldPath(path string) string {
	return strings.Replace(path, "12345678-1234-1234-1234-123456789abc", "ABCDEF01-0000-0000-0000-000000000000", 1)
}

func iosSaveFixture(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err = writeWhole(path, raw); err != nil {
		t.Fatal(err)
	}
}

func TestIOSNPMMovedLocalEntries(t *testing.T) {
	entries := iosCatalogFixture(t, 1)
	root, _ := IOSPackageTarget(entries[0].Spec)
	iosSaveFixture(t, filepath.Join(root, "package.json"), map[string]string{"main": "bundle.js"})
	body := []byte("export default {}")
	dir := filepath.Join(filepath.Dir(root), fmt.Sprintf("%x", sha256.Sum256(body)))
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "fixture.tools.js")
	gateway := filepath.Join(dir, "fixture.middleware.mjs")
	for _, target := range []string{file, gateway} {
		if err := os.WriteFile(target, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := iosOldPath(file)
	iosSaveFixture(t, ListPath(), List{Plugins: []Entry{{Spec: old, AutoUpdate: "off", Options: map[string]any{"mode": "test"}}, {Spec: iosOldPath(root), Off: true}, {Spec: "file://" + iosOldPath(gateway)}}, Prefer: map[string]string{"demo": old}, Left: []Left{{Package: old}}})
	l, err := LoadNow()
	if err != nil || len(l.Plugins) != 3 || l.Plugins[0].Spec != file || l.Plugins[0].AutoUpdate != "off" || l.Plugins[0].Options["mode"] != "test" || l.Prefer["demo"] != file || l.Left[0].Package != file || l.Plugins[1].Spec != root || !l.Plugins[1].Off || l.Plugins[2].Spec != gateway {
		t.Fatalf("bad relocation: %+v %v", l, err)
	}
	if err := SetOff(file, true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(ListPath())
	if err != nil || strings.Contains(string(data), "ABCDEF01-") {
		t.Fatal("old paths saved")
	}
}

func TestIOSNPMMovedPathBoundaries(t *testing.T) {
	iosCatalogFixture(t, 1)
	base := filepath.Dir(iosNPMRegistryPath())
	dir := filepath.Join(base, strings.Repeat("a", 64))
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "wrong.tools.js")
	if err := os.WriteFile(file, []byte("wrong digest"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "linked.tools.js")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, link, filepath.Join(dir, "missing.tools.js")} {
		old := iosOldPath(path)
		if iosCurrentBundle(old) != old {
			t.Fatal("unsafe script accepted")
		}
	}
}

func TestIOSNPMMovedSharedPackage(t *testing.T) {
	entries := iosCatalogFixture(t, 1)
	root, _ := IOSPackageTarget(entries[0].Spec)
	spec := "github:fixture/repo"
	name := Name(entries[0].Spec)
	old := iosOldPath(root)
	iosSaveFixture(t, iosNPMRegistryPath(), iosNPMRegistryMap{Packages: map[string]string{name: old}, Specs: map[string]string{spec: old}, Commits: map[string]string{spec: strings.Repeat("d", 40)}})
	if err := RegisterIOSPackage(entries[0].Spec, root); err != nil {
		t.Fatal(err)
	}
	if err := RemoveIOSPackage(entries[0].Spec); err != nil {
		t.Fatal(err)
	}
	if got, ok := IOSPackageTarget(spec); !ok || got != root || IOSGitPackageCommit(spec) == "" {
		t.Fatal("shared Git reference lost")
	}
	if err := RemoveIOSPackage(spec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Fatal("unused root left behind")
	}
}

func TestIOSNPMMovedRemove(t *testing.T) {
	t.Cleanup(Settle)
	entries := iosCatalogFixture(t, 2)
	root, _ := IOSPackageTarget(entries[0].Spec)
	other, _ := IOSPackageTarget(entries[1].Spec)
	m, err := readIOSRegistry()
	if err != nil {
		t.Fatal(err)
	}
	m.Packages = maps.Clone(m.Packages)
	for name, p := range m.Packages {
		m.Packages[name] = iosOldPath(p)
	}
	if actual, err := readIOSRegistry(); err != nil || actual.Packages[Name(entries[0].Spec)] != root {
		t.Fatal("fixture changed the live registry before the write")
	}
	iosSaveFixture(t, iosNPMRegistryPath(), m)
	iosSaveFixture(t, ListPath(), List{Plugins: entries})
	if err := Remove(context.Background(), entries[0].Spec); err != nil {
		t.Fatal(err)
	}
	after, err := LoadNow()
	if err != nil || len(after.Plugins) != 1 || after.Plugins[0].Spec != entries[1].Spec {
		t.Fatal("wrong installed list")
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Fatal("orphaned root")
	}
	if p, ok := IOSPackageTarget(entries[1].Spec); !ok || p != other {
		t.Fatal("removed unrelated package")
	}
}

func TestIOSNPMMovedFingerprint(t *testing.T) {
	entries := iosCatalogFixture(t, 2)
	root, _ := IOSPackageTarget(entries[0].Spec)
	other, _ := IOSPackageTarget(entries[1].Spec)
	const name = "@magpie-community/page-fingerprint"
	iosSaveFixture(t, filepath.Join(root, "package.json"), map[string]string{"name": name})
	m := iosNPMRegistryMap{Packages: map[string]string{name: iosOldPath(root)}, Fingerprint: iosOldPath(root)}
	iosSaveFixture(t, iosNPMRegistryPath(), m)
	if !IOSFingerprintVerified(root) || IOSFingerprintVerified(other) {
		t.Fatal("verification did not follow exact bundle")
	}
	for _, bad := range []string{"", iosOldPath(other), strings.Replace(iosOldPath(root), "ABCDEF01", "ZZZZZZZZ", 1)} {
		m.Fingerprint = bad
		iosSaveFixture(t, iosNPMRegistryPath(), m)
		if IOSFingerprintVerified(root) {
			t.Fatal("unrelated verification reused")
		}
	}
}

func TestIOSNPMMovedRunTool(t *testing.T) {
	t.Cleanup(Settle)
	iosCatalogFixture(t, 1)
	const name = "example.tools.js"
	code, err := PrepareMobile(name, `import { tool } from "@opencode-ai/plugin"
export default async () => ({tool:{check:tool({args:{},async execute(){return "ready"}})}})`)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(code + strings.Repeat(" ", mobileLimit))
	folder := filepath.Join(filepath.Dir(iosNPMRegistryPath()), fmt.Sprintf("%x", sha256.Sum256(body)))
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, name)
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	iosSaveFixture(t, ListPath(), List{Plugins: []Entry{{Spec: iosOldPath(file)}}})
	ctx := context.Background()
	result, err := RunTool(ctx, file, "check", json.RawMessage(`{}`), "test")
	if err != nil || result.Text != "ready" {
		t.Fatalf("tool failed after container move: %+v %v", result, err)
	}
	if err := Remove(ctx, file); err != nil {
		t.Fatal(err)
	}
	if l, err := LoadNow(); err != nil || len(l.Plugins) != 0 {
		t.Fatalf("stale tool after removal: %+v %v", l, err)
	}
}

func TestIOSNPMMovedLocalReference(t *testing.T) {
	entries := iosCatalogFixture(t, 2)
	root, _ := IOSPackageTarget(entries[0].Spec)
	other, _ := IOSPackageTarget(entries[1].Spec)
	name := Name(entries[0].Spec)
	iosSaveFixture(t, filepath.Join(other, "package.json"), map[string]string{"name": name})
	iosSaveFixture(t, ListPath(), List{Plugins: []Entry{{Spec: iosOldPath(root), Off: true}}})
	iosSaveFixture(t, iosNPMRegistryPath(), iosNPMRegistryMap{Packages: map[string]string{name: iosOldPath(root)}})
	if err := RegisterIOSPackage(entries[0].Spec, other); err != nil {
		t.Fatal(err)
	}
	if iosPackageRootName(root) != name {
		t.Fatal("update removed a disabled local import")
	}
	iosSaveFixture(t, ListPath(), List{Plugins: []Entry{{Spec: iosOldPath(other)}}})
	if err := RemoveIOSPackage(entries[0].Spec); err != nil || iosPackageRootName(other) != name {
		t.Fatalf("uninstall damaged local import: %v", err)
	}
}

func TestIOSNPMMovedMissingPackage(t *testing.T) {
	t.Cleanup(Settle)
	entries := iosCatalogFixture(t, 1)
	spec := entries[0].Spec
	base := filepath.Dir(iosNPMRegistryPath())
	missing := filepath.Join(base, "bundle-"+strings.Repeat("f", 64))
	iosSaveFixture(t, iosNPMRegistryPath(), iosNPMRegistryMap{Packages: map[string]string{Name(spec): iosOldPath(missing)}})
	iosSaveFixture(t, ListPath(), List{Plugins: entries})
	if _, ok := IOSPackageTarget(spec); ok {
		t.Fatal("missing package resolved")
	}
	if err := Remove(context.Background(), spec); err != nil {
		t.Fatal(err)
	}
	m, err := readIOSRegistry()
	if err != nil || len(m.Packages) != 0 {
		t.Fatal("missing package still registered")
	}
	if l, err := LoadNow(); err != nil || len(l.Plugins) != 0 {
		t.Fatal("stale entry on relaunch")
	}
}
