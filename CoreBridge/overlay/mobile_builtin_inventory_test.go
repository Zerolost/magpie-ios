package plugin

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"testing"
	"time"
)

type iosNode22BuiltinInventoryProbe struct {
	Modules                 []string `json:"modules"`
	BareAccepted            []string `json:"bareAccepted"`
	PrefixedAccepted        []string `json:"prefixedAccepted"`
	BareRequireAccepted     []string `json:"bareRequireAccepted"`
	PrefixedRequireAccepted []string `json:"prefixedRequireAccepted"`
	BunIsBuiltin            bool     `json:"bunIsBuiltin"`
	BunRequireIsBun         bool     `json:"bunRequireIsBun"`
}

func iosNode22BuiltinSet(t *testing.T, label string, names []string, node22 map[string]struct{}) map[string]struct{} {
	t.Helper()
	if len(names) == 0 {
		t.Fatalf("%s inventory is empty", label)
	}
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		if name == "" {
			t.Fatalf("%s inventory contains an empty name", label)
		}
		if _, exists := set[name]; exists {
			t.Fatalf("%s inventory contains duplicate %q", label, name)
		}
		set[name] = struct{}{}
		if node22 != nil {
			if _, exists := node22[name]; !exists {
				t.Fatalf("%s exposes non-Node-22 builtin %q", label, name)
			}
		}
	}
	return set
}

func iosNode22BuiltinDifference(left, right map[string]struct{}) []string {
	var difference []string
	for name := range left {
		if _, exists := right[name]; !exists {
			difference = append(difference, name)
		}
	}
	sort.Strings(difference)
	return difference
}

func iosNode22AssertSameBuiltinSet(t *testing.T, label string, got, want []string) {
	t.Helper()
	gotSet := iosNode22BuiltinSet(t, label+" actual", got, nil)
	wantSet := iosNode22BuiltinSet(t, label+" expected", want, nil)
	missing := iosNode22BuiltinDifference(wantSet, gotSet)
	extra := iosNode22BuiltinDifference(gotSet, wantSet)
	if len(missing) != 0 || len(extra) != 0 {
		t.Fatalf("%s mismatch: missing=%v extra=%v", label, missing, extra)
	}
}

func iosNode22BuiltinProbeSource(nodeIDs string, writeToStdout bool) string {
	probe := `const nodeIds = ` + nodeIDs + `
const mod = require('node:module')
const result = {
  modules: mod.builtinModules,
  bareAccepted: nodeIds.filter(id => mod.isBuiltin(id)),
  prefixedAccepted: nodeIds.filter(id => mod.isBuiltin('node:' + id)),
  bareRequireAccepted: nodeIds.filter(id => { try { require(id); return true } catch { return false } }),
  prefixedRequireAccepted: nodeIds.filter(id => { try { require('node:' + id); return true } catch { return false } }),
  bunIsBuiltin: mod.isBuiltin('bun'),
  bunRequireIsBun: require('bun') === Bun
}
`
	if writeToStdout {
		return probe + `process.stdout.write(JSON.stringify(result))
`
	}
	return probe + `module.exports.onRequest = () => JSON.stringify(result)
`
}

func TestIOSNode22BuiltinInventoryMainWorkerDifferential(t *testing.T) {
	reference := iosNode22(t, t.TempDir(), "-e", `process.stdout.write(JSON.stringify(require('node:module').builtinModules))`)
	var nodeIDs []string
	if err := json.Unmarshal([]byte(reference), &nodeIDs); err != nil {
		t.Fatalf("decode Node 22 builtin inventory: %v: %q", err, reference)
	}
	nodeSet := iosNode22BuiltinSet(t, "Node 22 reference", nodeIDs, nil)
	for _, name := range nodeIDs {
		if strings.HasPrefix(name, "node:") {
			t.Fatalf("Node 22 builtinModules unexpectedly contains a node: alias: %q", name)
		}
	}
	if _, exists := nodeSet["child_process"]; !exists {
		t.Fatal("Node 22 reference inventory omitted child_process")
	}
	if _, exists := nodeSet["bun"]; exists {
		t.Fatal("Node 22 reference inventory unexpectedly contains the host-only bun entry")
	}

	nodeIDsJSON, err := json.Marshal(nodeIDs)
	if err != nil {
		t.Fatal(err)
	}
	probe := iosNode22BuiltinProbeSource(string(nodeIDsJSON), false)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	mainVM, err := mobileLoad(ctx, probe, "")
	if err != nil {
		t.Fatalf("load main-runtime builtin probe: %v", err)
	}
	var mainCall struct {
		Body string `json:"body"`
	}
	if err := mainVM.call(ctx, "onRequest", map[string]any{}, &mainCall); err != nil {
		t.Fatalf("call main-runtime builtin probe: %v", err)
	}
	var mainInventory iosNode22BuiltinInventoryProbe
	if err := json.Unmarshal([]byte(mainCall.Body), &mainInventory); err != nil {
		t.Fatalf("decode main-runtime builtin inventory: %v: %q", err, mainCall.Body)
	}

	root, workerVM := iosWorkerFixture(t, `return {output:'fixture'}`)
	workerName := "builtin-inventory.cjs"
	iosWorkerFile(t, root, workerName, iosNode22BuiltinProbeSource(string(nodeIDsJSON), true))
	workerArgs, err := json.Marshal([]string{workerName})
	if err != nil {
		t.Fatal(err)
	}
	workerRaw, err := workerVM.startWorker("run", string(workerArgs))
	if err != nil {
		t.Fatalf("run worker builtin probe: %v", err)
	}
	var workerResult iosWorkerResult
	if err := json.Unmarshal([]byte(workerRaw), &workerResult); err != nil {
		t.Fatalf("decode worker result: %v: %q", err, workerRaw)
	}
	var workerInventory iosNode22BuiltinInventoryProbe
	if err := json.Unmarshal([]byte(workerResult.Stdout), &workerInventory); err != nil {
		t.Fatalf("decode worker builtin inventory: %v: %q", err, workerResult.Stdout)
	}

	workerExpected := append([]string(nil), iosWorkerNodeModules[:]...)
	mainExpected := append(append([]string(nil), workerExpected...), "child_process")
	workerSet := iosNode22CheckBuiltinInventory(t, "worker", workerInventory.Modules, workerExpected, nodeSet)
	mainSet := iosNode22CheckBuiltinInventory(t, "main runtime", mainInventory.Modules, mainExpected, nodeSet)
	iosNode22AssertSameBuiltinSet(t, "worker bare isBuiltin", workerInventory.BareAccepted, workerInventory.Modules)
	iosNode22AssertSameBuiltinSet(t, "worker node: isBuiltin", workerInventory.PrefixedAccepted, workerInventory.Modules)
	iosNode22AssertSameBuiltinSet(t, "worker bare require", workerInventory.BareRequireAccepted, workerInventory.Modules)
	iosNode22AssertSameBuiltinSet(t, "worker node: require", workerInventory.PrefixedRequireAccepted, workerInventory.Modules)
	iosNode22AssertSameBuiltinSet(t, "main bare isBuiltin", mainInventory.BareAccepted, mainInventory.Modules)
	iosNode22AssertSameBuiltinSet(t, "main node: isBuiltin", mainInventory.PrefixedAccepted, mainInventory.Modules)
	iosNode22AssertSameBuiltinSet(t, "main bare require", mainInventory.BareRequireAccepted, mainInventory.Modules)
	iosNode22AssertSameBuiltinSet(t, "main node: require", mainInventory.PrefixedRequireAccepted, mainInventory.Modules)
	if workerInventory.BunIsBuiltin || !workerInventory.BunRequireIsBun {
		t.Fatalf("worker bun boundary: isBuiltin=%t requireReturnsBun=%t", workerInventory.BunIsBuiltin, workerInventory.BunRequireIsBun)
	}
	if mainInventory.BunIsBuiltin || !mainInventory.BunRequireIsBun {
		t.Fatalf("main bun boundary: isBuiltin=%t requireReturnsBun=%t", mainInventory.BunIsBuiltin, mainInventory.BunRequireIsBun)
	}

	mainOnly := iosNode22BuiltinDifference(mainSet, workerSet)
	workerOnly := iosNode22BuiltinDifference(workerSet, mainSet)
	if len(mainOnly) != 1 || mainOnly[0] != "child_process" || len(workerOnly) != 0 {
		t.Fatalf("unexpected main/worker builtin delta: main-only=%v worker-only=%v", mainOnly, workerOnly)
	}
}

func iosNode22CheckBuiltinInventory(t *testing.T, label string, got, want []string, node22 map[string]struct{}) map[string]struct{} {
	t.Helper()
	gotSet := iosNode22BuiltinSet(t, label, got, node22)
	wantSet := iosNode22BuiltinSet(t, label+" Go allowlist", want, node22)
	missing := iosNode22BuiltinDifference(wantSet, gotSet)
	extra := iosNode22BuiltinDifference(gotSet, wantSet)
	if len(missing) != 0 || len(extra) != 0 {
		t.Fatalf("%s runtime inventory differs from its allowlist: missing=%v extra=%v", label, missing, extra)
	}
	return gotSet
}
