package plugin

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func iosNode22Failure(t *testing.T, directory string, args ...string) string {
	t.Helper()
	binary, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("Node 22 is required for this differential test: %v", err)
	}
	version, err := exec.Command(binary, "--version").Output()
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(version)), "v22.") {
		t.Fatalf("Node 22 is required for this differential test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = directory
	output, err := command.CombinedOutput()
	if err == nil {
		t.Fatalf("Node 22 unexpectedly accepted invalid package resolution: %s", output)
	}
	return string(output)
}

func iosNode22Strict(t *testing.T, directory string, args ...string) string {
	t.Helper()
	binary, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("Node 22 is required for this differential test: %v", err)
	}
	version, err := exec.Command(binary, "--version").Output()
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(version)), "v22.") {
		t.Fatalf("Node 22 is required for this differential test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = directory
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Node 22 reference failed: %v: %s", err, output)
	}
	return string(output)
}

func iosWorkerImportWrite(t *testing.T, root, reference, name, source string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	iosNode22Write(t, reference, name, source)
}

func TestIOSNode22PackageImportsDifferential(t *testing.T) {
	_, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	root := vm.bundleRoot
	reference := t.TempDir()
	files := map[string]string{
		"package.json":                                          `{"imports":{"#mode":{"import":"./src/mode-import.mjs","require":"./src/mode-require.cjs","default":"./src/mode-default.cjs"},"#feature/*":{"import":"./src/features/*.mjs","require":"./src/features/*.cjs"},"#feature/private/*":null,"#feature/no-match/*":{"development":"./src/features/nope/*.mjs"},"#external/*":"@scope/alias-dep/*","#scope":{"import":"./src/root-scope-import.mjs","require":"./src/root-scope-require.cjs"},"#cycle-a":"#cycle-b","#cycle-b":"#cycle-a"}}`,
		"src/mode-import.mjs":                                   `export default 'import-mode'`,
		"src/mode-require.cjs":                                  `module.exports='require-mode'`,
		"src/mode-default.cjs":                                  `module.exports='default-mode'`,
		"src/features/alpha.mjs":                                `export default 'feature-import'`,
		"src/features/alpha.cjs":                                `module.exports='feature-require'`,
		"src/root-scope-import.mjs":                             `export default 'root-import-scope'`,
		"src/root-scope-require.cjs":                            `module.exports='root-require-scope'`,
		"node_modules/@scope/alias-dep/package.json":            `{"exports":{"./*":{"import":"./esm/*.mjs","require":"./cjs/*.cjs"}}}`,
		"node_modules/@scope/alias-dep/esm/alpha.mjs":           `export default 'external-import'`,
		"node_modules/@scope/alias-dep/cjs/alpha.cjs":           `module.exports='external-require'`,
		"node_modules/nested/package.json":                      `{"exports":{".":{"import":"./entry.mjs","require":"./entry.cjs"}},"imports":{"#scope":{"import":"./scope-import.mjs","require":"./scope-require.cjs"}}}`,
		"node_modules/nested/entry.mjs":                         `import value from '#scope'; export default value`,
		"node_modules/nested/entry.cjs":                         `module.exports=require('#scope')`,
		"node_modules/nested/scope-import.mjs":                  `export default 'nested-import-scope'`,
		"node_modules/nested/scope-require.cjs":                 `module.exports='nested-require-scope'`,
		"node_modules/export-map/package.json":                  `{"exports":{"./feature/*":{"import":"./features/broad/*.mjs","require":"./features/broad/*.cjs"},"./feature/private/*":{"import":"./features/private/*.mjs","require":"./features/private/*.cjs"},"./feature/blocked/*":null,"./feature/unavailable/*":{"development":"./features/unavailable/*.mjs"}}}`,
		"node_modules/export-map/features/broad/item.mjs":       `export default 'broad-import'`,
		"node_modules/export-map/features/broad/item.cjs":       `module.exports='broad-require'`,
		"node_modules/export-map/features/private/item.mjs":     `export default 'private-import'`,
		"node_modules/export-map/features/private/item.cjs":     `module.exports='private-require'`,
		"node_modules/export-map/features/unavailable/item.mjs": `export default 'unavailable'`,
		"node_modules/types-only/package.json":                  `{"exports":{"types":"./index.d.ts"}}`,
		"node_modules/types-only/index.d.ts":                    `export declare const value: string`,
		"main.mjs":                                              `import mode from '#mode'; import feature from '#feature/alpha'; import external from '#external/alpha'; import nested from 'nested'; import exported from 'export-map/feature/private/item'; process.stdout.write(JSON.stringify({mode,feature,external,nested,exported}))`,
		"main.cjs":                                              `const mode=require('#mode'); const feature=require('#feature/alpha'); const external=require('#external/alpha'); const nested=require('nested'); const exported=require('export-map/feature/private/item'); process.stdout.write(JSON.stringify({mode,feature,external,nested,exported}))`,
		"error-import-null.cjs":                                 `require('#feature/private/item')`,
		"error-import-no-match.cjs":                             `require('#feature/no-match/item')`,
		"error-export-null.cjs":                                 `require('export-map/feature/blocked/item')`,
		"error-export-no-match.cjs":                             `require('export-map/feature/unavailable/item')`,
		"error-types-only.cjs":                                  `require('types-only')`,
		"error-cycle.cjs":                                       `require('#cycle-a')`,
	}
	for name, source := range files {
		iosWorkerImportWrite(t, root, reference, name, source)
	}
	for _, name := range []string{"main.mjs", "main.cjs"} {
		t.Run(name, func(t *testing.T) {
			want := iosNode22Strict(t, reference, "--conditions=browser", name)
			args, err := json.Marshal([]string{name})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := vm.startWorker("run", string(args))
			var result iosWorkerResult
			if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
				t.Fatalf("iPhone runtime failed for %s: %s: %v", name, raw, err)
			}
			if result.Stdout != want {
				t.Fatalf("Node 22 mismatch for %s: Node=%q iPhone=%q", name, want, result.Stdout)
			}
		})
	}
	failures := []struct {
		name string
		code string
	}{
		{"error-import-null.cjs", "ERR_PACKAGE_IMPORT_NOT_DEFINED"},
		{"error-import-no-match.cjs", "ERR_PACKAGE_IMPORT_NOT_DEFINED"},
		{"error-export-null.cjs", "ERR_PACKAGE_PATH_NOT_EXPORTED"},
		{"error-export-no-match.cjs", "ERR_PACKAGE_PATH_NOT_EXPORTED"},
		{"error-types-only.cjs", "ERR_PACKAGE_PATH_NOT_EXPORTED"},
		{"error-cycle.cjs", ""},
	}
	for _, failure := range failures {
		t.Run(failure.name, func(t *testing.T) {
			output := iosNode22Failure(t, reference, failure.name)
			if failure.code != "" && !strings.Contains(output, failure.code) {
				t.Fatalf("Node 22 error did not contain %s: %s", failure.code, output)
			}
			args, err := json.Marshal([]string{failure.name})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := vm.startWorker("run", string(args)); err == nil {
				t.Fatalf("iPhone runtime accepted invalid package resolution for %s", failure.name)
			}
		})
	}
}

func TestIOSNode22PackageTargetArrayDifferential(t *testing.T) {
	_, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	root := vm.bundleRoot
	reference := t.TempDir()
	files := map[string]string{
		"src/package.json":                             `{"imports":{"#fallback":[null,"../outside.cjs","./fallback.cjs"],"#feature/*":[null,"../outside/*.cjs","./features/*.cjs"]}}`,
		"src/fallback.cjs":                             `module.exports='alias-root'`,
		"src/features/alpha.cjs":                       `module.exports='alias-feature'`,
		"src/main.mjs":                                 `import root from 'array-target'; import feature from 'array-target/feature/alpha'; import alias from '#fallback'; import aliasFeature from '#feature/alpha'; import condition from 'ios-condition'; process.stdout.write(JSON.stringify({root,feature,alias,aliasFeature,condition}))`,
		"src/main.cjs":                                 `const root=require('array-target'); const feature=require('array-target/feature/alpha'); const alias=require('#fallback'); const aliasFeature=require('#feature/alpha'); const condition=require('ios-condition'); process.stdout.write(JSON.stringify({root,feature,alias,aliasFeature,condition}))`,
		"node_modules/array-target/package.json":       `{"exports":{".":[null,"../outside.cjs","./root.cjs"],"./feature/*":[null,"../outside/*.cjs","./features/*.cjs"]}}`,
		"node_modules/array-target/root.cjs":           `module.exports='export-root'`,
		"node_modules/array-target/features/alpha.cjs": `module.exports='export-feature'`,
		"node_modules/ios-condition/package.json":      `{"exports":{".":{"ios":{"import":"./ios.mjs","require":"./ios.cjs"},"browser":{"import":"./browser.mjs","require":"./browser.cjs"},"default":"./default.cjs"}}}`,
		"node_modules/ios-condition/ios.mjs":           `export default 'ios-import'`,
		"node_modules/ios-condition/ios.cjs":           `module.exports='ios-require'`,
		"node_modules/ios-condition/browser.mjs":       `export default 'browser-import'`,
		"node_modules/ios-condition/browser.cjs":       `module.exports='browser-require'`,
		"node_modules/ios-condition/default.cjs":       `module.exports='default'`,
	}
	for name, source := range files {
		iosWorkerImportWrite(t, root, reference, name, source)
	}
	for _, name := range []string{"src/main.mjs", "src/main.cjs"} {
		t.Run(name, func(t *testing.T) {
			want := iosNode22Strict(t, reference, "--conditions=ios", "--conditions=browser", name)
			args, err := json.Marshal([]string{name})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := vm.startWorker("run", string(args))
			var result iosWorkerResult
			if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
				t.Fatalf("iPhone runtime failed for %s: %s: %v", name, raw, err)
			}
			if result.Stdout != want {
				t.Fatalf("Node 22 mismatch for %s: Node=%q iPhone=%q", name, want, result.Stdout)
			}
		})
	}
}

func TestIOSNode22PackageSelfReferenceDifferential(t *testing.T) {
	_, vm := iosWorkerFixture(t, `return {output:'fixture'}`)
	root := vm.bundleRoot
	reference := t.TempDir()
	files := map[string]string{
		"src/package.json": `{"name":"self-fixture","exports":{"./feature":{"import":"./feature.mjs","require":"./feature.cjs"}}}`,
		"src/feature.mjs":  `export default 'esm-self'`,
		"src/feature.cjs":  `module.exports='cjs-self'`,
		"src/main.mjs":     `import value from 'self-fixture/feature'; process.stdout.write(value)`,
		"src/main.cjs":     `process.stdout.write(require('self-fixture/feature'))`,
	}
	for name, source := range files {
		iosWorkerImportWrite(t, root, reference, name, source)
	}
	for _, name := range []string{"src/main.mjs", "src/main.cjs"} {
		t.Run(name, func(t *testing.T) {
			want := iosNode22Strict(t, reference, name)
			args, err := json.Marshal([]string{name})
			if err != nil {
				t.Fatal(err)
			}
			raw, err := vm.startWorker("run", string(args))
			var result iosWorkerResult
			if err != nil || json.Unmarshal([]byte(raw), &result) != nil {
				t.Fatalf("iPhone runtime failed for %s: %s: %v", name, raw, err)
			}
			if result.Stdout != want {
				t.Fatalf("Node 22 mismatch for %s: Node=%q iPhone=%q", name, want, result.Stdout)
			}
		})
	}
}
