package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

type iosCatalogCancelContext struct {
	context.Context
	cancel   context.CancelFunc
	checks   atomic.Int32
	cancelAt int32
}

func (c *iosCatalogCancelContext) Err() error {
	if c.checks.Add(1) >= c.cancelAt {
		c.cancel()
	}
	return c.Context.Err()
}

func iosWriteCatalogEntries(t *testing.T, entries []Entry) *IOSCatalog {
	t.Helper()
	raw, err := json.Marshal(List{Plugins: entries})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeWhole(ListPath(), raw); err != nil {
		t.Fatal(err)
	}
	catalog, err := IOSActiveCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestIOSCatalogProductionContextCancelsDuringResolution(t *testing.T) {
	entries := iosCatalogFixture(t, 16)
	catalog := iosWriteCatalogEntries(t, entries)
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &iosCatalogCancelContext{Context: base, cancel: cancel, cancelAt: 4}
	_, err := catalog.ResolveEntriesContext(ctx, catalog.Entries)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ResolveEntriesContext error = %v, want context.Canceled", err)
	}
}

func TestIOSCatalogProductionResolverMatchesLegacyOutput(t *testing.T) {
	entries := iosCatalogFixture(t, 16)
	want, err := IOSWindowPackages(entries)
	if err != nil {
		t.Fatal(err)
	}
	catalog := &IOSCatalog{}
	got, err := catalog.ResolveEntriesContext(context.Background(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolved roots differ from legacy output: got %v want %v", got, want)
	}
}

func TestIOSCatalogProductionResolverKeepsFailureIsolation(t *testing.T) {
	entries := iosCatalogFixture(t, 2)
	validPath := filepath.Join(t.TempDir(), "path-plugin")
	if err := os.Mkdir(validPath, 0700); err != nil {
		t.Fatal(err)
	}
	badRoot := Target(entries[1].Spec)
	if err := os.RemoveAll(badRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badRoot, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	entries = append(entries, Entry{Spec: "file://" + validPath}, Entry{Spec: "@fixture/off", Off: true})
	catalog := &IOSCatalog{}
	got, err := catalog.ResolveEntriesContext(context.Background(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got[entries[0].Spec]; !ok {
		t.Fatal("valid package was not isolated from replaced package")
	}
	if _, ok := got[entries[1].Spec]; ok {
		t.Fatal("replaced package was accepted")
	}
	if got["file://"+validPath] != validPath {
		t.Fatalf("valid path = %q, want %q", got["file://"+validPath], validPath)
	}
	if _, ok := got[entries[3].Spec]; ok {
		t.Fatal("off entry was resolved")
	}
	link := filepath.Join(t.TempDir(), "path-link")
	if err := os.Symlink(validPath, link); err != nil {
		t.Fatal(err)
	}
	got, err = (&IOSCatalog{}).ResolveEntriesContext(context.Background(), []Entry{{Spec: "file://" + link}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("symlink path was accepted: %v", got)
	}
}

func TestIOSCatalogProductionHostToolFailureIsolation(t *testing.T) {
	npmEntries := iosCatalogFixture(t, 1)
	localRoot := filepath.Join(iosPackageBase(), "bundle-"+strings.Repeat("b", 64))
	if err := os.Mkdir(localRoot, 0700); err != nil {
		t.Fatal(err)
	}
	localSpec := filepath.Join(localRoot, "path.plugin.js")
	code, err := PrepareMobile(filepath.Base(localSpec), `import { tool } from "@opencode-ai/plugin"; export default async () => ({tool:{check:tool({args:{},async execute(){return "ready"}})}})`)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localSpec, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	iosWriteCatalogEntries(t, []Entry{{Spec: npmEntries[0].Spec}, {Spec: localSpec}})
	if err := writeWhole(iosNPMRegistryPath(), []byte(`{"packages":`)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	loaded, err := mobilePlugins(ctx)
	if err != nil || len(loaded) != 1 || loaded[0].Spec != localSpec || loaded[0].Error != "" || len(loaded[0].Tools) != 1 || loaded[0].Tools[0].Name != "check" {
		t.Fatalf("loaded = %+v, err = %v", loaded, err)
	}
	answer, err := mobileRunTool(ctx, localSpec, "check", json.RawMessage(`{}`), "test")
	if err != nil || answer.Text != "ready" {
		t.Fatalf("tool answer = %+v, err = %v", answer, err)
	}
}

func TestIOSCatalogProductionRegistryFastPath(t *testing.T) {
	raw := []byte(" {\n \t\"packages\" : {\"x\":\"目录}一\",\"b\":\"\"}, \"fingerprint\":\"🪶\", \"specs\":{},\"commits\":{\"k\":\"v\"}}\r\n")
	var want iosNPMRegistryMap
	got, ok := iosPlainRegistry(raw)
	if !ok || json.Unmarshal(raw, &want) != nil || !reflect.DeepEqual(got, want) {
		t.Fatal("indented registry differs")
	}
	for i := range raw {
		prefix := raw[:i]
		if _, accepted := iosPlainRegistry(prefix); accepted && !json.Valid(prefix) {
			t.Fatalf("accepted truncation at %d", i)
		}
	}
	for i := range raw {
		raw[i] = 0
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("retained mutable bytes")
	}
	for _, invalid := range []string{`{"packages":{"x":"v",}}`, `{"packages":{},}`, `{"packages":{"x":"v" "b":"t"}}`, `{"packages":{}}{}`, "{\"packages\":{\"a\":\"\x01\"}}", "{\"packages\":{\"a\":\"\xff\"}}", `{"packages":{"x":"a\\b"}}`, `{"packages":{},"packages":{}}`} {
		if _, accepted := iosPlainRegistry([]byte(invalid)); accepted {
			t.Fatalf("expected fallback: %q", invalid)
		}
	}
}

func TestIOSCatalogProductionRegistryDecoding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	reader := iosRegistryReader{}
	for _, raw := range []string{
		`{"packages":{"a":"插件","b":"/some/path"},"specs":{"b":"c"},"commits":{"x":"y"},"fingerprint":"test"}`,
		`{"packages":{"a":"one","a":"two"}}`,
		`{"packages":{"a":"one"},"packages":{"b":"two"}}`,
		`{"packages":{"x":"\u0041"}}`, `{"PACKAGES":{}}`, `{"packages":{"x":null}}`,
		`{"packages":null}`, `{"packages":{},"extra":1}`, `{"packages":{"x":2}}`, `{"packages":{}}notjson`,
	} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		var want iosNPMRegistryMap
		valid := json.Unmarshal([]byte(raw), &want) == nil && want.Packages != nil
		got, err := reader.read(path)
		if (err == nil) != valid || valid && !reflect.DeepEqual(got, want) {
			t.Fatalf("registry %s: %+v %v, want %+v valid %v", raw, got, err, want, valid)
		}
	}
}

func TestIOSCatalogProductionManifestBounds(t *testing.T) {
	entries := iosCatalogFixture(t, 1)
	root := Target(entries[0].Spec)
	manifest := filepath.Join(root, "package.json")
	resolve := func(valid bool) {
		t.Helper()
		roots, err := (&IOSCatalog{}).ResolveEntriesContext(context.Background(), entries)
		if err != nil || (roots[entries[0].Spec] == root) != valid {
			t.Fatalf("roots %v error %v, want valid %v", roots, err, valid)
		}
	}
	resolve(true)
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.Rename(manifest, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, manifest); err != nil {
		t.Fatal(err)
	}
	resolve(false)
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{8192, 8193, 1 << 20, 1<<20 + 1} {
		raw := `{"name":"@fixture/entry-0"}`
		if err := os.WriteFile(manifest, []byte(raw+strings.Repeat(" ", size-len(raw))), 0600); err != nil {
			t.Fatal(err)
		}
		resolve(size <= 1<<20)
	}
}

func TestIOSCatalogProductionRegistryBufferReuse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	reader := iosRegistryReader{}
	for _, size := range []int{32767, 32768, 32769, 65536} {
		for _, value := range []string{"first", "other", "other", "first"} {
			raw := `{"packages":{"name":"` + value + `"}}`
			raw += strings.Repeat(" ", size-len(raw))
			if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := reader.read(path)
			if err != nil || got.Packages["name"] != value {
				t.Fatalf("read %d: got %v %v", size, got, err)
			}
		}
		if err := os.WriteFile(path, []byte(`{"packages":{}}`+strings.Repeat(" ", size)+"x"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := reader.read(path); err == nil {
			t.Fatal("accepted malformed tail")
		}
	}
}

func TestIOSCatalogProductionSpecClassification(t *testing.T) {
	m := iosNPMRegistryMap{}
	for _, spec := range []string{"", "@scope/pkg@1.0.0", "test", "test@1", "owner/repo#v1", "owner/repo#", "foo/.bar", "a/b/c", "./foo@bar", "file:///path", "/file", `C:\users`, `\\share\folder`, "https://github.com/user/repo", "git+https://example.invalid/foo", "gitlab:owner/repo", "包名@1"} {
		git, name, _ := m.lookup(spec)
		if git != IsGit(spec) || iosCatalogIsPath(spec) != IsPath(spec) || !git && name != Name(spec) {
			t.Errorf("unexpected classification for %q: git=%v name=%q", spec, git, name)
		}
	}
}

func TestIOSCatalogProductionReopensRegistry(t *testing.T) {
	base := t.TempDir()
	dir := iosTakeDirectory(base)
	if dir == nil {
		t.Fatal("open directory")
	}
	defer dir.dispose()
	path := filepath.Join(base, iosRegistryFile)
	reader := iosRegistryReader{}
	for i, text := range []string{"one", "two", "one", "six"} {
		target := path
		if i == 2 {
			target += ".new"
		}
		if err := os.WriteFile(target, []byte(`{"packages":{"plugin":"`+text+`"}}`), 0600); err != nil {
			t.Fatal(err)
		}
		if target != path {
			if err := os.Rename(target, path); err != nil {
				t.Fatal(err)
			}
		}
		for j := 0; j < 2; j++ {
			got, err := reader.readDirectory(context.Background(), dir)
			if err != nil || got.Packages["plugin"] != text {
				t.Fatalf("attempt %d,%d got %v: %v", i, j, got, err)
			}
		}
	}
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.readDirectory(context.Background(), dir); err == nil || dir.registry != nil {
		t.Fatal("accepted replaced registry")
	}
}

func TestIOSCatalogProductionDirectoryOwnership(t *testing.T) {
	base := t.TempDir()
	first := iosTakeDirectory(base)
	if first == nil {
		t.Fatal("missing first handle")
	}
	second := iosTakeDirectory(base)
	if second == nil || first.fd == second.fd {
		t.Fatal("active directory was shared")
	}
	first.release()
	defer second.release()
	third := iosTakeDirectory(base)
	if third == nil || third.fd == second.fd {
		t.Fatal("active handle was reused")
	}
	defer third.release()
	if _, err := iosRegistry.readAt(context.Background(), base, second.fd); err != nil {
		t.Fatal(err)
	}
}

func TestIOSCatalogProductionFileLengthGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snapshot")
	for _, size := range []int{1, 32767, 32768, 32769, 65536, 70001} {
		content := strings.Repeat("x", size)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		for _, delta := range []int{0, -1, 1} {
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			data, err := iosReadCatalogFile(context.Background(), int(file.Fd()), int64(size+delta), make([]byte, 32768))
			file.Close()
			if delta == 0 && (err != nil || string(data) != content) || delta != 0 && err == nil {
				t.Fatalf("size %d delta %d: read %d, err %v", size, delta, len(data), err)
			}
		}
	}
}

func TestIOSCatalogProductionChecksReplacedDirectory(t *testing.T) {
	entries := iosCatalogFixture(t, 1)
	base := iosPackageBase()
	original := base + ".original"
	check := func(want bool) {
		t.Helper()
		catalog := &IOSCatalog{Entries: entries}
		_, root, found, err := catalog.ResolveSpecContext(context.Background(), entries[0].Spec)
		if err != nil || !found || (root != "") != want || catalog.Incomplete == want {
			t.Fatalf("changed package directory: found %v, root %q, error %v, want valid %v", found, root, err, want)
		}
	}
	check(true)
	check(true)
	if err := os.Rename(base, original); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err := os.Symlink(original, base); err != nil {
		t.Fatal(err)
	}
	check(false)
	if err := os.Remove(base); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(original, base); err != nil {
		t.Fatal(err)
	}
	check(true)
	if err := os.Rename(base, original); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestIOSCatalogProductionRefreshesChangedManifest(t *testing.T) {
	entries := iosCatalogFixture(t, 1)
	path := filepath.Join(Target(entries[0].Spec), "package.json")
	for _, name := range []string{"@fixture/entry-0", "@fixture/entry-1", "@fixture/entry-0"} {
		if err := os.WriteFile(path, []byte(`{"name":"`+name+`"}`), 0600); err != nil {
			t.Fatal(err)
		}
		roots, err := (&IOSCatalog{}).ResolveEntriesContext(context.Background(), entries)
		if err != nil || (len(roots) == 1) != (name == "@fixture/entry-0") {
			t.Fatalf("%s: roots %v, err %v", name, roots, err)
		}
	}
}
