from __future__ import annotations

import argparse
import hashlib
import json
import math
import os
import re
import shutil
import statistics
import subprocess
import sys
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from catalog_perf_common import PERF_DIR, ROOT, WORKLOADS, caller_contract, caller_contract_text, canonical_json_hash, git_text, paths_sha256, resolve_revision, tree_sha256, validate_workloads

SOURCE_INPUTS = ["CoreBridge", "UPSTREAM_SHA"]
DEFAULT_SAMPLES = 200
PROBE_TEMPLATE = r'''package plugin

import (
  "context"
  "crypto/sha256"
  "encoding/hex"
  "encoding/json"
  "errors"
  "fmt"
  "os"
  "path/filepath"
  "reflect"
  "runtime"
  "sort"
  "strconv"
  "strings"
  "sync/atomic"
  "testing"
  "time"
)

type catalogProbeProfile struct {
  id string
  tier string
  npm int
  git int
  paths int
  off int
  noise int
  manifestBytes int
  modes []string
}

type catalogProbeFixture struct {
  allEntries []Entry
  activeEntries []Entry
  want map[string]string
  singleSpec string
  registry iosNPMRegistryMap
  root string
}

type catalogProbeResult struct {
  roots map[string]string
  entry Entry
  root string
  found bool
}

var catalogProbeProfiles = []catalogProbeProfile{
__PROFILE_ROWS__
}

const catalogProbeCandidate = __CANDIDATE__

func catalogProbeList(ctx context.Context, entries []Entry) (map[string]string, error) {
  catalog := &IOSCatalog{Entries: entries}
__LIST_SETUP__
  roots := make(map[string]string, len(catalog.Entries))
  for _, entry := range catalog.Entries {
__LIST_CTX_TOP__
    if MobileKind(entry.Spec) == "hooks" || entry.Off {
      continue
    }
__LIST_RESOLVE__
    if err != nil {
      return nil, err
    }
    if root != "" {
      roots[entry.Spec] = root
    }
  }
__LIST_CTX_END__
  return roots, nil
}

func catalogProbeSingle(ctx context.Context, entries []Entry, spec string) (Entry, string, bool, error) {
  catalog := &IOSCatalog{Entries: entries}
__SINGLE_SETUP__
__SINGLE_CTX_SETUP__
  for _, entry := range catalog.Entries {
__SINGLE_CTX_TOP__
    if entry.Spec != spec || MobileKind(entry.Spec) == "hooks" {
      continue
    }
__SINGLE_RESOLVE__
    if err != nil {
      return Entry{}, "", false, err
    }
    return entry, root, true, nil
  }
__SINGLE_CTX_END__
  return Entry{}, "", false, nil
}

func catalogProbeManifest(name string, target int) []byte {
  prefix := fmt.Sprintf(`{"name":%q,"version":"1.0.0","description":"`, name)
  suffix := `"}`
  filler := target - len(prefix) - len(suffix)
  if filler < 0 {
    filler = 0
  }
  return []byte(prefix + strings.Repeat("x", filler) + suffix)
}

func catalogProbeResetRegistry() {
  iosRegistry = iosRegistryReader{}
}

func catalogProbeWriteRegistry(mapping iosNPMRegistryMap) error {
  raw, err := json.Marshal(mapping)
  if err != nil {
    return err
  }
  if err := os.MkdirAll(filepath.Dir(iosNPMRegistryPath()), 0700); err != nil {
    return err
  }
  return os.WriteFile(iosNPMRegistryPath(), raw, 0600)
}

func catalogProbeFixtureFor(t *testing.T, profile catalogProbeProfile, mode string) catalogProbeFixture {
  t.Helper()
  fixtureRoot := filepath.Join(os.Getenv("CATALOG_FIXTURE_ROOT"), profile.id, mode)
  if err := os.RemoveAll(fixtureRoot); err != nil {
    t.Fatal(err)
  }
  home := filepath.Join(fixtureRoot, "home")
  t.Setenv("XDG_CONFIG_HOME", home)
  if err := os.MkdirAll(home, 0700); err != nil {
    t.Fatal(err)
  }
  base := iosPackageBase()
  if err := os.MkdirAll(base, 0700); err != nil {
    t.Fatal(err)
  }
  mapping := iosNPMRegistryMap{Packages: map[string]string{}, Specs: map[string]string{}}
  all := make([]Entry, 0, profile.npm+profile.git+profile.paths+profile.off)
  want := map[string]string{}
  slot := 1
  addPackage := func(name, spec string, git bool) string {
    root := filepath.Join(base, fmt.Sprintf("bundle-%064x", slot))
    slot++
    if err := os.MkdirAll(root, 0700); err != nil {
      t.Fatal(err)
    }
    if err := os.WriteFile(filepath.Join(root, "package.json"), catalogProbeManifest(name, profile.manifestBytes), 0600); err != nil {
      t.Fatal(err)
    }
    if git {
      mapping.Specs[spec] = root
    } else {
      mapping.Packages[name] = root
    }
    all = append(all, Entry{Spec: spec})
    want[spec] = root
    return root
  }
  for index := 0; index < profile.npm; index++ {
    name := fmt.Sprintf("@bench/npm-%d", index)
    addPackage(name, name+"@1.0.0", false)
  }
  for index := 0; index < profile.git; index++ {
    name := fmt.Sprintf("@bench/git-%d", index)
    addPackage(name, fmt.Sprintf("benchowner/repo-%d#v1", index), true)
  }
  for index := 0; index < profile.paths; index++ {
    local := filepath.Join(fixtureRoot, fmt.Sprintf("local-%d.js", index))
    if err := os.WriteFile(local, []byte("export default {}\n"), 0600); err != nil {
      t.Fatal(err)
    }
    spec := "file://" + local
    all = append(all, Entry{Spec: spec})
    want[spec] = local
  }
  for index := 0; index < profile.off; index++ {
    all = append(all, Entry{Spec: fmt.Sprintf("@bench/off-%d@1.0.0", index), Off: true})
  }
  for index := 0; index < profile.noise; index++ {
    name := fmt.Sprintf("@bench/noise-%d", index)
    root := filepath.Join(base, fmt.Sprintf("bundle-%064x", slot))
    slot++
    if err := os.MkdirAll(root, 0700); err != nil {
      t.Fatal(err)
    }
    if err := os.WriteFile(filepath.Join(root, "package.json"), catalogProbeManifest(name, profile.manifestBytes), 0600); err != nil {
      t.Fatal(err)
    }
    mapping.Packages[name] = root
  }
  if err := catalogProbeWriteRegistry(mapping); err != nil {
    t.Fatal(err)
  }
  active := make([]Entry, 0, len(all))
  for _, entry := range all {
    if !entry.Off {
      active = append(active, entry)
    }
  }
  singleSpec := ""
  if len(active) > 0 {
    singleSpec = active[len(active)/2].Spec
  }
  catalogProbeResetRegistry()
  return catalogProbeFixture{allEntries: all, activeEntries: active, want: want, singleSpec: singleSpec, registry: mapping, root: fixtureRoot}
}

func catalogProbeOperation(ctx context.Context, fixture catalogProbeFixture, kind string) (catalogProbeResult, error) {
  if kind == "list" {
    roots, err := catalogProbeList(ctx, fixture.activeEntries)
    return catalogProbeResult{roots: roots}, err
  }
  entry, root, found, err := catalogProbeSingle(ctx, fixture.activeEntries, fixture.singleSpec)
  return catalogProbeResult{entry: entry, root: root, found: found}, err
}

func catalogProbeDigest(kind string, result catalogProbeResult) (int, string) {
  if kind == "single" {
    raw := fmt.Sprintf("%t\n%s\n%s", result.found, result.entry.Spec, result.root)
    digest := sha256.Sum256([]byte(raw))
    count := 0
    if result.found {
      count = 1
    }
    return count, hex.EncodeToString(digest[:])
  }
  keys := make([]string, 0, len(result.roots))
  for key := range result.roots {
    keys = append(keys, key)
  }
  sort.Strings(keys)
  var builder strings.Builder
  for _, key := range keys {
    builder.WriteString(key)
    builder.WriteByte('\n')
    builder.WriteString(result.roots[key])
    builder.WriteByte('\n')
  }
  digest := sha256.Sum256([]byte(builder.String()))
  return len(result.roots), hex.EncodeToString(digest[:])
}

func catalogProbeAssertResult(t *testing.T, kind string, fixture catalogProbeFixture, result catalogProbeResult) {
  t.Helper()
  if kind == "list" {
    if !reflect.DeepEqual(result.roots, fixture.want) {
      t.Fatalf("list roots differ: got=%v want=%v", result.roots, fixture.want)
    }
    return
  }
  if fixture.singleSpec == "" {
    if result.found || result.root != "" {
      t.Fatalf("empty single selection returned found=%t root=%q", result.found, result.root)
    }
    return
  }
  expected := fixture.want[fixture.singleSpec]
  if !result.found || result.entry.Spec != fixture.singleSpec || result.root != expected {
    t.Fatalf("single resolver differs: entry=%q root=%q found=%t want=%q", result.entry.Spec, result.root, result.found, expected)
  }
}

func catalogProbeParseRange(t *testing.T) (int, int) {
  t.Helper()
  start, err := strconv.Atoi(os.Getenv("CATALOG_START"))
  if err != nil || start < 0 {
    t.Fatalf("invalid CATALOG_START")
  }
  count, err := strconv.Atoi(os.Getenv("CATALOG_COUNT"))
  if err != nil || count < 1 {
    t.Fatalf("invalid CATALOG_COUNT")
  }
  return start, count
}

func catalogProbeTierSelected(tier string) bool {
  for _, selected := range strings.Split(os.Getenv("CATALOG_TIERS"), ",") {
    if selected == tier {
      return true
    }
  }
  return false
}

func catalogProbeMeasure(t *testing.T, profile catalogProbeProfile, fixture catalogProbeFixture, kind, mode string, start, count int) {
  t.Helper()
  warmCount := 2
  for index := 0; index < warmCount; index++ {
    if mode == "cold_registry" {
      catalogProbeResetRegistry()
    }
    result, err := catalogProbeOperation(context.Background(), fixture, kind)
    if err != nil {
      t.Fatal(err)
    }
    catalogProbeAssertResult(t, kind, fixture, result)
  }
  for index := 0; index < count; index++ {
    if mode == "cold_registry" {
      catalogProbeResetRegistry()
    }
    runtime.GC()
    contextValue := context.Background()
    var before runtime.MemStats
    var after runtime.MemStats
    runtime.ReadMemStats(&before)
    began := time.Now()
    result, err := catalogProbeOperation(contextValue, fixture, kind)
    elapsed := time.Since(began).Nanoseconds()
    runtime.ReadMemStats(&after)
    if err != nil {
      t.Fatal(err)
    }
    runtime.KeepAlive(result)
    catalogProbeAssertResult(t, kind, fixture, result)
    resultCount, digest := catalogProbeDigest(kind, result)
    fmt.Printf("catalog-sample\t%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\n", profile.id, mode, kind, start+index, elapsed, after.TotalAlloc-before.TotalAlloc, resultCount, digest)
  }
}

type catalogProbeCancelContext struct {
  context.Context
  cancel context.CancelFunc
  checks atomic.Int32
  cancelAt int32
}

func (c *catalogProbeCancelContext) Err() error {
  if c.checks.Add(1) >= c.cancelAt {
    c.cancel()
  }
  return c.Context.Err()
}

func TestCatalogMixedBoundary(t *testing.T) {
  profile := catalogProbeProfile{id: "boundary", tier: "T3", npm: 1, git: 1, paths: 1, off: 1, noise: 2, manifestBytes: 512, modes: []string{"warm_registry"}}
  fixture := catalogProbeFixtureFor(t, profile, "warm_registry")
  validRoot := fixture.registry.Packages["@bench/npm-0"]
  linkedRoot := filepath.Join(iosPackageBase(), "bundle-"+strings.Repeat("f", 64))
  if err := os.Symlink(validRoot, linkedRoot); err != nil {
    t.Fatal(err)
  }
  fixture.registry.Packages["@bench/symlink"] = linkedRoot
  if err := catalogProbeWriteRegistry(fixture.registry); err != nil {
    t.Fatal(err)
  }
  pathSpec := ""
  for _, entry := range fixture.activeEntries {
    if IsPath(entry.Spec) {
      pathSpec = entry.Spec
      break
    }
  }
  if pathSpec == "" {
    t.Fatal("mixed fixture lacks a local path entry")
  }
  pathRoot := Target(pathSpec)
  pathLink := filepath.Join(fixture.root, "path-link.js")
  if err := os.Symlink(pathRoot, pathLink); err != nil {
    t.Fatal(err)
  }
  entries := append([]Entry(nil), fixture.activeEntries...)
  entries = append(entries, Entry{Spec: "@bench/symlink@1.0.0"}, Entry{Spec: "@bench/missing@1.0.0"}, Entry{Spec: "file://" + pathLink}, Entry{Spec: "@bench/disabled@1.0.0", Off: true})
  got, err := catalogProbeList(context.Background(), entries)
  if err != nil {
    t.Fatal(err)
  }
  if !reflect.DeepEqual(got, fixture.want) {
    t.Fatalf("mixed boundary results differ: got=%v want=%v", got, fixture.want)
  }
  npmSpec := "@bench/npm-0@1.0.0"
  if err := os.WriteFile(iosNPMRegistryPath(), []byte("{broken"), 0600); err != nil {
    t.Fatal(err)
  }
  catalogProbeResetRegistry()
  isolated, err := catalogProbeList(context.Background(), []Entry{{Spec: npmSpec}, {Spec: pathSpec}})
  if err != nil {
    t.Fatal(err)
  }
  if !reflect.DeepEqual(isolated, map[string]string{pathSpec: pathRoot}) {
    t.Fatalf("registry failure escaped to valid local path: got=%v", isolated)
  }
}

func TestCatalogCancellationContract(t *testing.T) {
  if !catalogProbeCandidate {
    t.Skip("legacy production resolver has no context-aware resolver contract")
  }
  var profile catalogProbeProfile
  for _, item := range catalogProbeProfiles {
    if item.id == "production-typical" {
      profile = item
      break
    }
  }
  fixture := catalogProbeFixtureFor(t, profile, "warm_registry")
  base, cancel := context.WithCancel(context.Background())
  ctx := &catalogProbeCancelContext{Context: base, cancel: cancel, cancelAt: 4}
  roots, err := catalogProbeList(ctx, fixture.activeEntries)
  cancel()
  if !errors.Is(err, context.Canceled) || roots != nil {
    t.Fatalf("list cancellation = roots:%v err:%v", roots, err)
  }
  base, cancel = context.WithCancel(context.Background())
  ctx = &catalogProbeCancelContext{Context: base, cancel: cancel, cancelAt: 4}
  entry, root, found, err := catalogProbeSingle(ctx, fixture.activeEntries, fixture.singleSpec)
  cancel()
  if !errors.Is(err, context.Canceled) || found || entry.Spec != "" || root != "" {
    t.Fatalf("single cancellation = entry:%q root:%q found:%t err:%v", entry.Spec, root, found, err)
  }
}

func TestCatalogProductionProbe(t *testing.T) {
  start, count := catalogProbeParseRange(t)
  for _, profile := range catalogProbeProfiles {
    if !catalogProbeTierSelected(profile.tier) {
      continue
    }
    for _, mode := range profile.modes {
      for _, kind := range []string{"list", "single"} {
        t.Run(profile.id+"/"+mode+"/"+kind, func(t *testing.T) {
          fixture := catalogProbeFixtureFor(t, profile, mode)
          catalogProbeMeasure(t, profile, fixture, kind, mode, start, count)
        })
      }
    }
  }
}

'''


def utc_stamp() -> str:
  return datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")


def go_quote(value: str) -> str:
  return json.dumps(value)


def go_profile(profile: dict[str, Any]) -> str:
  modes = ",".join(go_quote(mode) for mode in profile["cache_modes"])
  return "{id:" + go_quote(profile["id"]) + ",tier:" + go_quote(profile["scale_tier"]) + f",npm:{profile['active_npm']},git:{profile['active_git']},paths:{profile['active_paths']},off:{profile['off_entries']},noise:{profile['registry_noise']},manifestBytes:{profile['manifest_bytes']},modes:[]string{{{modes}}}}}"


def make_probe(side: str, profiles: list[dict[str, Any]]) -> str:
  if side == "candidate":
    resolver_setup = "  resolver := newIOSCatalogResolver(ctx, catalog)\n  defer resolver.close()"
    list_resolve = "    root, err := resolver.resolve(entry)"
    single_resolve = "    root, err := resolver.resolve(entry)"
    list_ctx_top = "    if err := ctx.Err(); err != nil {\n      return nil, err\n    }"
    list_ctx_end = "  if err := ctx.Err(); err != nil {\n    return nil, err\n  }"
    single_ctx_setup = "  if err := ctx.Err(); err != nil {\n    return Entry{}, \"\", false, err\n  }"
    single_ctx_top = "    if err := ctx.Err(); err != nil {\n      return Entry{}, \"\", false, err\n    }"
    single_ctx_end = "  if err := ctx.Err(); err != nil {\n    return Entry{}, \"\", false, err\n  }"
    candidate = "true"
  else:
    resolver_setup = ""
    list_resolve = "    root := catalog.Resolve(entry.Spec)\n    var err error"
    single_resolve = "    root := catalog.Resolve(entry.Spec)\n    var err error"
    list_ctx_top = "    if err := ctx.Err(); err != nil {\n      return nil, err\n    }"
    list_ctx_end = "  if err := ctx.Err(); err != nil {\n    return nil, err\n  }"
    single_ctx_setup = ""
    single_ctx_top = ""
    single_ctx_end = ""
    candidate = "false"
  replacements = {
    "__PROFILE_ROWS__": ",\n".join(go_profile(profile) for profile in profiles) + ",",
    "__CANDIDATE__": candidate,
    "__LIST_SETUP__": resolver_setup,
    "__SINGLE_SETUP__": resolver_setup,
    "__LIST_CTX_TOP__": list_ctx_top,
    "__LIST_CTX_END__": list_ctx_end,
    "__LIST_RESOLVE__": list_resolve,
    "__SINGLE_CTX_SETUP__": single_ctx_setup,
    "__SINGLE_CTX_TOP__": single_ctx_top,
    "__SINGLE_CTX_END__": single_ctx_end,
    "__SINGLE_RESOLVE__": single_resolve,
  }
  result = PROBE_TEMPLATE
  for key, value in replacements.items():
    result = result.replace(key, value)
  return result


def input_contract(revision_arg: str, workloads_path: Path) -> dict[str, Any]:
  manifest, expanded = validate_workloads(workloads_path)
  revision = resolve_revision(revision_arg)
  baseline_pin = git_text(revision, "UPSTREAM_SHA").strip()
  candidate_pin = (ROOT / "UPSTREAM_SHA").read_text().strip()
  if len(baseline_pin) != 40 or baseline_pin != candidate_pin:
    raise ValueError(f"blocked: baseline and candidate UPSTREAM_SHA differ: {baseline_pin} vs {candidate_pin}")
  baseline_hash = canonical_json_hash({name: hashlib.sha256(git_text(revision, name).encode()).hexdigest() for name in ("CoreBridge/overlay/mobile_host.go", "CoreBridge/overlay/mobile_catalog.go", "CoreBridge/overlay/mobile_provider.go")})
  baseline_contract = caller_contract_text(
    git_text(revision, "CoreBridge/overlay/mobile_host.go"),
    git_text(revision, "CoreBridge/overlay/mobile_catalog.go"),
    git_text(revision, "CoreBridge/overlay/mobile_provider.go"),
    "baseline",
    baseline_hash,
  )
  candidate_hash = paths_sha256(ROOT, SOURCE_INPUTS)
  candidate_contract = caller_contract_text(
    (ROOT / "CoreBridge/overlay/mobile_host.go").read_text(),
    (ROOT / "CoreBridge/overlay/mobile_catalog.go").read_text(),
    (ROOT / "CoreBridge/overlay/mobile_provider.go").read_text(),
    "candidate",
    candidate_hash,
  )
  return {"manifest": manifest, "expanded": expanded, "baseline_revision": revision, "upstream_sha": baseline_pin, "baseline_contract": baseline_contract, "candidate_contract": candidate_contract}


def inside(path: Path, parent: Path) -> bool:
  resolved = path.resolve()
  base = parent.resolve()
  return resolved == base or base in resolved.parents


def validate_prepared(prepared_dir: Path, workloads_path: Path, baseline_arg: str | None) -> dict[str, Any]:
  prepared = prepared_dir.resolve()
  manifest_path = prepared / "prepared.json"
  if not manifest_path.is_file():
    raise ValueError(f"blocked: missing source-preparation manifest {manifest_path}")
  try:
    record = json.loads(manifest_path.read_text())
  except json.JSONDecodeError as error:
    raise ValueError(f"blocked: invalid source-preparation manifest: {error}") from error
  if record.get("schema") != 1 or record.get("status") != "prepared":
    raise ValueError(f"blocked: source preparation status is {record.get('status')!r}, not prepared")
  if hashlib.sha256(workloads_path.read_bytes()).hexdigest() != record.get("workload_manifest_sha256"):
    raise ValueError("blocked: workload manifest differs from the prepared fixture input")
  baseline_revision = record.get("baseline_revision")
  if baseline_arg and resolve_revision(baseline_arg) != baseline_revision:
    raise ValueError("blocked: requested baseline revision differs from prepared baseline")
  current_candidate_hash = paths_sha256(ROOT, SOURCE_INPUTS)
  if current_candidate_hash != record.get("source_inputs", {}).get("candidate", {}).get("tree_sha256"):
    raise ValueError("blocked: candidate CoreBridge/UPSTREAM_SHA changed after source preparation")
  if (ROOT / "UPSTREAM_SHA").read_text().strip() != record.get("upstream_sha"):
    raise ValueError("blocked: current candidate upstream pin differs from prepared source")
  generated: dict[str, Any] = {}
  contracts: dict[str, Any] = {}
  for side in ("baseline", "candidate"):
    staged_input = prepared / "inputs" / side
    source = Path(record.get("generated_sources", {}).get(side, {}).get("root", "")).resolve()
    if not inside(staged_input, prepared) or not inside(source, prepared):
      raise ValueError(f"blocked: {side} source path escapes isolated preparation directory")
    source_record = record.get("source_inputs", {}).get(side, {})
    if paths_sha256(staged_input, SOURCE_INPUTS) != source_record.get("tree_sha256"):
      raise ValueError(f"blocked: staged {side} source input hash changed")
    generated_record = record.get("generated_sources", {}).get(side, {})
    closure_hash = tree_sha256(source)
    if closure_hash != generated_record.get("closure_sha256"):
      raise ValueError(f"blocked: generated {side} source closure hash changed")
    contract = caller_contract(source, side)
    if contract != record.get("caller_contracts", {}).get(side):
      raise ValueError(f"blocked: generated {side} caller contract changed")
    if (staged_input / "UPSTREAM_SHA").read_text().strip() != record.get("upstream_sha"):
      raise ValueError(f"blocked: staged {side} source uses a different upstream pin")
    generated[side] = {"root": str(source), "closure_sha256": closure_hash, "input_sha256": source_record["tree_sha256"]}
    contracts[side] = contract
  return {"record": record, "prepared_dir": prepared, "baseline_revision": baseline_revision, "generated_sources": generated, "caller_contracts": contracts}


def toolchain_info(go_command: str, source: Path) -> dict[str, Any]:
  executable = shutil.which(go_command)
  if executable is None:
    raise ValueError(f"blocked: Go toolchain not found: {go_command}")
  version = subprocess.check_output([executable, "version"], text=True).strip()
  go_mod = (source / "go.mod").read_text()
  match_required = re.search(r"^go\s+([0-9]+\.[0-9]+(?:\.[0-9]+)?)\s*$", go_mod, re.MULTILINE)
  match_actual = re.search(r"\bgo([0-9]+\.[0-9]+(?:\.[0-9]+)?)\b", version)
  if match_required is None or match_actual is None:
    raise ValueError(f"blocked: cannot establish Go toolchain compatibility from {version!r}")
  def version_tuple(value: str) -> tuple[int, int, int]:
    parts = [int(part) for part in value.split(".")]
    return tuple((parts + [0, 0, 0])[:3])
  required = version_tuple(match_required.group(1))
  actual = version_tuple(match_actual.group(1))
  if actual < required:
    raise ValueError(f"blocked: Go {match_required.group(1)} or newer is required by the source; found {version}")
  return {"executable": str(Path(executable).resolve()), "version": version, "go_directive": match_required.group(1)}


def output_path(value: str | None, prepared_dir: Path) -> Path:
  requested = Path(value) if value else PERF_DIR / "runs" / f"catalog-production-{utc_stamp()}"
  path = requested if requested.is_absolute() else ROOT / requested
  path = path.resolve()
  if inside(path, prepared_dir):
    raise ValueError(f"refusing output inside source preparation directory: {path}")
  for protected in (ROOT / "build", ROOT / "CoreBridge", ROOT / "Native"):
    if inside(path, protected):
      raise ValueError(f"refusing runner output inside protected source tree: {path}")
  if path.exists():
    raise ValueError(f"output already exists; refusing overwrite: {path}")
  return path


def parse_tiers(value: str, manifest: dict[str, Any]) -> list[str]:
  requested = [part.strip() for part in value.split(",") if part.strip()]
  valid = {item["id"] for item in manifest["scale_tiers"]}
  if not requested or len(requested) != len(set(requested)) or any(tier not in valid for tier in requested):
    raise ValueError(f"invalid --tiers value {value!r}; choose unique values from {','.join(sorted(valid))}")
  return requested


def parse_go_log(text: str, side: str) -> tuple[list[dict[str, Any]], dict[str, str]]:
  samples: list[dict[str, Any]] = []
  tests: dict[str, str] = {}
  for line in text.splitlines():
    try:
      event = json.loads(line)
    except json.JSONDecodeError:
      continue
    action = event.get("Action")
    test_name = event.get("Test")
    if test_name and action in ("pass", "skip", "fail"):
      tests[test_name] = action
    output = event.get("Output", "")
    if not isinstance(output, str) or "catalog-sample\t" not in output:
      continue
    for output_line in output.splitlines():
      if "catalog-sample\t" not in output_line:
        continue
      fields = output_line.split("catalog-sample\t", 1)[1].strip().split("\t")
      if len(fields) != 8:
        raise ValueError(f"invalid raw catalog sample line: {output_line!r}")
      profile_id, mode, kind, sample_index, duration_ns, alloc_bytes, result_count, digest = fields
      samples.append({"side": side, "profile_id": profile_id, "cache_mode": mode, "resolver_kind": kind, "sample_index": int(sample_index), "latency_ns": int(duration_ns), "alloc_bytes": int(alloc_bytes), "result_count": int(result_count), "result_sha256": digest})
  return samples, tests


def run_block(go: str, source: Path, side: str, probe: Path, output: Path, fixture_root: Path, tiers: list[str], start: int, count: int, block: int) -> tuple[list[dict[str, Any]], dict[str, str], dict[str, Any]]:
  virtual = source / "internal" / "plugin" / "catalog_production_probe_test.go"
  overlay = output / f"overlay-{side}.json"
  overlay.write_text(json.dumps({"Replace": {str(virtual): str(probe)}}, indent=2) + "\n")
  command = [go, "test", "-json", "-vet=off", "-count=1", "-timeout=12m", "-tags=nogui", f"-overlay={overlay}", "-run", "^(TestCatalogCancellationContract|TestCatalogMixedBoundary|TestCatalogProductionProbe)$", "./internal/plugin"]
  environment = os.environ.copy()
  environment["GOTOOLCHAIN"] = "local"
  environment["GOFLAGS"] = "-mod=readonly"
  environment["GOCACHE"] = str(output / "go-cache" / side)
  environment["CATALOG_TIERS"] = ",".join(tiers)
  environment["CATALOG_START"] = str(start)
  environment["CATALOG_COUNT"] = str(count)
  environment["CATALOG_FIXTURE_ROOT"] = str(fixture_root)
  process = subprocess.run(command, cwd=source, env=environment, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
  log_path = output / f"{side}-block-{block:03d}.go-test.jsonl"
  log_path.write_text(process.stdout)
  command_record = {"side": side, "block": block, "sample_start": start, "sample_count": count, "command": command, "cwd": str(source), "exit_code": process.returncode, "log": str(log_path), "env_overrides": {"GOTOOLCHAIN": "local", "GOFLAGS": "-mod=readonly", "GOCACHE": environment["GOCACHE"], "CATALOG_TIERS": environment["CATALOG_TIERS"], "CATALOG_START": environment["CATALOG_START"], "CATALOG_COUNT": environment["CATALOG_COUNT"], "CATALOG_FIXTURE_ROOT": environment["CATALOG_FIXTURE_ROOT"]}}
  if process.returncode != 0:
    kind = "failed" if "\"Action\":\"fail\"" in process.stdout or "FAIL" in process.stdout else "blocked"
    raise RuntimeError(f"{kind}: {side} go test block {block} exited {process.returncode}; see {log_path}")
  samples, tests = parse_go_log(process.stdout, side)
  return samples, tests, command_record


def percentile(values: list[float], quantile: float) -> float:
  if not values:
    raise ValueError("cannot calculate percentile from an empty sample")
  ordered = sorted(values)
  position = (len(ordered) - 1) * quantile
  lower = math.floor(position)
  upper = math.ceil(position)
  if lower == upper:
    return ordered[lower]
  weight = position - lower
  return ordered[lower] * (1 - weight) + ordered[upper] * weight


def expected_groups(profiles: list[dict[str, Any]], tiers: list[str]) -> dict[tuple[str, str, str], dict[str, Any]]:
  groups: dict[tuple[str, str, str], dict[str, Any]] = {}
  for profile in profiles:
    if profile["scale_tier"] not in tiers:
      continue
    for mode in profile["cache_modes"]:
      for kind in ("list", "single"):
        groups[(profile["id"], mode, kind)] = profile
  return groups


def summarize_cases(samples: list[dict[str, Any]], groups: dict[tuple[str, str, str], dict[str, Any]], requested: int, manifest: dict[str, Any]) -> dict[str, dict[str, Any]]:
  rows: dict[tuple[str, str, str], dict[str, list[dict[str, Any]]]] = {}
  minimum = int(manifest["production_gate"]["p95_gate_min_samples"])
  for sample in samples:
    key = (sample["profile_id"], sample["cache_mode"], sample["resolver_kind"])
    if key not in groups:
      raise ValueError(f"unexpected probe sample {key}")
    rows.setdefault(key, {"baseline": [], "candidate": []})[sample["side"]].append(sample)
  result: dict[str, dict[str, Any]] = {}
  for key, profile in groups.items():
    old = rows.get(key, {}).get("baseline", [])
    new = rows.get(key, {}).get("candidate", [])
    old.sort(key=lambda item: item["sample_index"])
    new.sort(key=lambda item: item["sample_index"])
    complete = len(old) == requested and len(new) == requested and [item["sample_index"] for item in old] == list(range(requested)) and [item["sample_index"] for item in new] == list(range(requested))
    paired_equal = complete and all(left["result_sha256"] == right["result_sha256"] and left["result_count"] == right["result_count"] for left, right in zip(old, new))
    case_id = f"{key[0]}__{key[1]}__{key[2]}"
    if not complete:
      result[case_id] = {"profile_id": key[0], "scale_tier": profile["scale_tier"], "implementation_difficulty": profile["implementation_difficulty"], "cache_mode": key[1], "resolver_kind": key[2], "requested_samples_per_side": requested, "baseline_samples": len(old), "candidate_samples": len(new), "complete": False, "result_equivalent_all_samples": False, "p95_stability": "exploratory_only", "performance_gate": False, "stress_only": profile["scale_tier"] == "T4", "status": "blocked_incomplete_samples"}
      continue
    old_lat = [item["latency_ns"] for item in old]
    new_lat = [item["latency_ns"] for item in new]
    old_alloc = [item["alloc_bytes"] for item in old]
    new_alloc = [item["alloc_bytes"] for item in new]
    old_p50 = statistics.median(old_lat)
    new_p50 = statistics.median(new_lat)
    old_p95 = percentile(old_lat, 0.95)
    new_p95 = percentile(new_lat, 0.95)
    old_alloc_p50 = statistics.median(old_alloc)
    new_alloc_p50 = statistics.median(new_alloc)
    decrease = 100 * (old_p50 - new_p50) / old_p50 if old_p50 else None
    p95_regression = 100 * (new_p95 - old_p95) / old_p95 if old_p95 else None
    allocation_regression = 100 * (new_alloc_p50 - old_alloc_p50) / old_alloc_p50 if old_alloc_p50 else None
    result[case_id] = {
      "profile_id": key[0],
      "scale_tier": profile["scale_tier"],
      "implementation_difficulty": profile["implementation_difficulty"],
      "cache_mode": key[1],
      "resolver_kind": key[2],
      "requested_samples_per_side": requested,
      "baseline_samples": len(old),
      "candidate_samples": len(new),
      "complete": True,
      "result_equivalent_all_samples": paired_equal,
      "baseline_p50_ns": old_p50,
      "candidate_p50_ns": new_p50,
      "baseline_p95_ns": old_p95,
      "candidate_p95_ns": new_p95,
      "latency_decrease_percent": decrease,
      "p95_regression_percent": p95_regression,
      "baseline_alloc_p50_bytes": old_alloc_p50,
      "candidate_alloc_p50_bytes": new_alloc_p50,
      "allocation_regression_percent": allocation_regression,
      "p95_stability": "stable_for_gate" if requested >= minimum else "exploratory_only",
      "performance_gate": False,
      "target_latency_decrease_percent": manifest["implementation_difficulties"][profile["implementation_difficulty"]]["target_latency_decrease_percent"],
      "stress_only": profile["scale_tier"] == "T4",
      "ordinary_production_benefit_claim": profile["scale_tier"] != "T4",
      "samples": {"baseline": old, "candidate": new},
      "status": "diagnostic" if paired_equal else "failed_result_mismatch",
    }
  return result


def apply_gate(cases: dict[str, dict[str, Any]], gate: dict[str, Any], gate_cases: list[str], requested: int, cancellation_status: str, boundary_status: dict[str, str], tiers: list[str], manifest: dict[str, Any]) -> dict[str, Any]:
  if "T2" not in tiers:
    return {"id": gate["id"], "status": "not_run", "reason": "T2 was not selected", "cases": []}
  minimum = int(gate["p95_gate_min_samples"])
  thresholds = manifest["implementation_difficulties"][gate["implementation_difficulty"]]
  results: list[dict[str, Any]] = []
  for case_id in gate_cases:
    case = cases.get(case_id)
    if case is None:
      results.append({"case_id": case_id, "status": "blocked_missing_case"})
      continue
    case["performance_gate"] = True
    case["target_latency_decrease_percent"] = gate["target_latency_decrease_percent"]
    case["max_p95_regression_percent"] = thresholds["max_p95_regression_percent"]
    case["max_allocation_regression_percent"] = thresholds["max_allocation_regression_percent"]
    case["cancellation_contract_status"] = cancellation_status
    case["mixed_boundary_status"] = boundary_status
    if requested < minimum:
      status = "blocked_insufficient_samples"
    elif not case.get("complete"):
      status = "blocked_incomplete_samples"
    elif not case.get("result_equivalent_all_samples"):
      status = "failed_result_mismatch"
    elif cancellation_status != "pass":
      status = "failed_cancellation_contract"
    elif case.get("latency_decrease_percent") is None or case["latency_decrease_percent"] < gate["target_latency_decrease_percent"]:
      status = "failed_latency_target"
    elif case.get("p95_regression_percent") is None or case["p95_regression_percent"] > thresholds["max_p95_regression_percent"]:
      status = "failed_p95_regression"
    elif case.get("allocation_regression_percent") is None or case["allocation_regression_percent"] > thresholds["max_allocation_regression_percent"]:
      status = "failed_allocation_regression"
    elif any(status != "pass" for status in boundary_status.values()):
      status = "failed_mixed_boundary_contract"
    else:
      status = "passed"
    case["status"] = status
    results.append({"case_id": case_id, "status": status, "latency_decrease_percent": case.get("latency_decrease_percent"), "p95_regression_percent": case.get("p95_regression_percent"), "allocation_regression_percent": case.get("allocation_regression_percent"), "result_equivalent_all_samples": case.get("result_equivalent_all_samples")})
  statuses = [item["status"] for item in results]
  if any(status.startswith("blocked") for status in statuses):
    overall = "blocked"
  elif any(status.startswith("failed") for status in statuses):
    overall = "failed"
  elif statuses and all(status == "passed" for status in statuses):
    overall = "passed"
  else:
    overall = "blocked"
  return {"id": gate["id"], "status": overall, "target_latency_decrease_percent": gate["target_latency_decrease_percent"], "p95_gate_min_samples": minimum, "samples_per_side": requested, "cases": results}


def write_json(path: Path, value: Any) -> None:
  path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n")


def validate_only(args: argparse.Namespace) -> dict[str, Any]:
  baseline = args.baseline or "HEAD"
  if args.prepared_dir and not args.baseline:
    manifest_path = args.prepared_dir.resolve() / "prepared.json"
    if manifest_path.is_file():
      baseline = json.loads(manifest_path.read_text()).get("baseline_revision", baseline)
  preflight = input_contract(baseline, args.workloads.resolve())
  tiers = parse_tiers(args.tiers, preflight["manifest"])
  prepared_info = None
  if args.prepared_dir:
    prepared_info = validate_prepared(args.prepared_dir, args.workloads.resolve(), args.baseline)
  return {
    "status": "validated_only",
    "measurement": "not-run",
    "materialization": "not-run",
    "baseline_revision": preflight["baseline_revision"],
    "upstream_sha": preflight["upstream_sha"],
    "tiers_selected_for_future_measurement": tiers,
    "samples_requested_for_future_measurement": args.samples,
    "workload_schema": preflight["manifest"]["schema"],
    "profile_count": len(preflight["manifest"]["profiles"]),
    "expanded_profile_modes": len(preflight["expanded"]),
    "baseline_contract": preflight["baseline_contract"],
    "candidate_contract": preflight["candidate_contract"],
    "prepared_source_validation": prepared_info is not None,
  }


def write_raw_samples(path: Path, samples: list[dict[str, Any]]) -> None:
  with path.open("w") as stream:
    for sample in sorted(samples, key=lambda row: (row["sample_index"], row["profile_id"], row["cache_mode"], row["resolver_kind"], row["side"])):
      stream.write(json.dumps(sample, sort_keys=True) + "\n")


def execute(args: argparse.Namespace) -> tuple[dict[str, Any], int]:
  if args.prepared_dir is None:
    raise ValueError("blocked: --prepared-dir is required for measurement; run prepare-catalog-sources.py first")
  prepared = validate_prepared(args.prepared_dir, args.workloads.resolve(), args.baseline)
  manifest, profiles = validate_workloads(args.workloads.resolve())
  tiers = parse_tiers(args.tiers, manifest)
  source_baseline = Path(prepared["generated_sources"]["baseline"]["root"])
  toolchain = toolchain_info(args.go, source_baseline)
  output = output_path(args.out_dir, prepared["prepared_dir"])
  output.parent.mkdir(parents=True, exist_ok=True)
  output.mkdir(exist_ok=False)
  baseline_probe = output / "catalog-production-probe-baseline_test.go"
  candidate_probe = output / "catalog-production-probe-candidate_test.go"
  baseline_probe.write_text(make_probe("baseline", manifest["profiles"]))
  candidate_probe.write_text(make_probe("candidate", manifest["profiles"]))
  fixture_root = output / "fixtures"
  fixture_root.mkdir()
  groups = expected_groups(profiles, tiers)
  samples: list[dict[str, Any]] = []
  command_records: list[dict[str, Any]] = []
  test_status: dict[str, dict[str, str]] = {"baseline": {}, "candidate": {}}
  sample_block_size = 50
  block_ranges = [(start, min(sample_block_size, args.samples - start)) for start in range(0, args.samples, sample_block_size)]
  execution_error: str | None = None
  execution_kind = ""
  try:
    for block, (start, count) in enumerate(block_ranges):
      side_order = ("baseline", "candidate") if block % 2 == 0 else ("candidate", "baseline")
      for side in side_order:
        source = Path(prepared["generated_sources"][side]["root"])
        probe = baseline_probe if side == "baseline" else candidate_probe
        block_samples, tests, command_record = run_block(toolchain["executable"], source, side, probe, output, fixture_root, tiers, start, count, block)
        samples.extend(block_samples)
        test_status[side].update(tests)
        command_records.append(command_record)
  except Exception as error:
    execution_error = str(error)
    execution_kind = "failed" if execution_error.startswith("failed:") else "blocked"
  source_after: dict[str, str] = {}
  for side in ("baseline", "candidate"):
    source = Path(prepared["generated_sources"][side]["root"])
    source_after[side] = tree_sha256(source)
    if source_after[side] != prepared["generated_sources"][side]["closure_sha256"] and execution_error is None:
      execution_error = f"blocked: {side} materialized source closure changed during resolver probe"
      execution_kind = "blocked"
  cases: dict[str, dict[str, Any]] = {}
  try:
    cases = summarize_cases(samples, groups, args.samples, manifest)
  except Exception as error:
    if execution_error is None:
      execution_error = f"blocked: cannot summarize raw samples: {error}"
      execution_kind = "blocked"
  gate = manifest["production_gate"]
  gate_case_ids = [f"{gate['profile_id']}__{mode}__{kind}" for mode in gate["cache_modes"] for kind in gate["resolver_kinds"]]
  cancellation_status = "pass" if test_status["candidate"].get("TestCatalogCancellationContract") == "pass" else "not_passed"
  boundary_status = {side: "pass" if test_status[side].get("TestCatalogMixedBoundary") == "pass" else "not_passed" for side in ("baseline", "candidate")}
  gate_result = apply_gate(cases, gate, gate_case_ids, args.samples, cancellation_status, boundary_status, tiers, manifest)
  raw_samples_path = output / "raw-samples.jsonl"
  write_raw_samples(raw_samples_path, samples)
  fixture_hash = canonical_json_hash({"workloads": manifest, "probe_template_sha256": hashlib.sha256(PROBE_TEMPLATE.encode()).hexdigest()})
  source_hashes = {
    side: {
      "revision": prepared["record"]["baseline_revision"] if side == "baseline" else prepared["record"]["candidate_revision"],
      "input_sha256": prepared["record"]["source_inputs"][side]["tree_sha256"],
      "generated_closure_sha256_before": prepared["generated_sources"][side]["closure_sha256"],
      "generated_closure_sha256_after": source_after[side],
      "catalog_sha256": prepared["record"]["generated_sources"][side]["catalog_sha256"],
      "caller_sha256": prepared["record"]["generated_sources"][side]["caller_sha256"],
      "caller_contract": prepared["caller_contracts"][side],
    }
    for side in ("baseline", "candidate")
  }
  if execution_error:
    overall = execution_kind
    exit_code = 1 if execution_kind == "failed" else 2
  elif gate_result["status"] == "failed":
    overall = "failed"
    exit_code = 1
  elif gate_result["status"] == "blocked":
    overall = "blocked"
    exit_code = 2
  elif any(case.get("status", "").startswith("blocked") for case in cases.values()):
    overall = "blocked"
    exit_code = 2
  elif any(case.get("status", "").startswith("failed") for case in cases.values()):
    overall = "failed"
    exit_code = 1
  elif boundary_status["baseline"] != "pass" or boundary_status["candidate"] != "pass" or cancellation_status != "pass":
    overall = "failed"
    exit_code = 1
  elif gate_result["status"] == "not_run":
    overall = "diagnostic_only"
    exit_code = 0
  else:
    overall = "passed"
    exit_code = 0
  report = {
    "schema": 1,
    "status": overall,
    "created_at_utc": datetime.now(timezone.utc).isoformat(),
    "run_dir": str(output),
    "scope": "host-only, production-call-shaped, resolver-only; not an App or device end-to-end run",
    "production_callers": ["mobilePlugins", "mobileRunTool"],
    "other_catalog_callers_excluded": ["mobile_hooks.go", "mobile_provider.go", "ios_usage_host.go"],
    "catalog_read_boundary": "IOSActiveCatalog list storage read, JSON decode and Off filtering are excluded; the active-entry fixture is prepared before each measured call.",
    "registry_boundary": "readIOSRegistry is within resolver timing; warm_registry keeps its existing process-global reader cache, cold_registry resets that reader before each sample.",
    "runtime_boundary": "mobileProviderEntry classification, mobileTools, mobileOpen, JS runtime and tool execution are excluded; resolver close is inside the call interval.",
    "cache_contract": "A fresh IOSCatalog and fresh production resolver are created for every measured call. No cross-call resolver result cache is reused.",
    "baseline_revision": prepared["baseline_revision"],
    "candidate_revision": prepared["record"]["candidate_revision"],
    "upstream_sha": prepared["record"]["upstream_sha"],
    "source_hashes": source_hashes,
    "toolchain": toolchain,
    "build_flags": ["-tags=nogui", "-vet=off", "-count=1", "-timeout=12m", "-mod=readonly", "-overlay=<isolated probe>", "no -race"],
    "fixture": {"provenance": manifest.get("provenance", {}), "fixture_sha256": fixture_hash, "workload_manifest_sha256": hashlib.sha256(args.workloads.read_bytes()).hexdigest(), "profile_ids": [profile["id"] for profile in profiles if profile["scale_tier"] in tiers], "tiers": tiers},
    "sampling": {"samples_per_side_per_case": args.samples, "p95_gate_min_samples": gate["p95_gate_min_samples"], "p95_stability": "stable_for_gate" if args.samples >= gate["p95_gate_min_samples"] else "exploratory_only", "side_order": "50-sample blocks alternate AB/BA; baseline and candidate execute in separate isolated trees", "sample_unit": "one production-call-shaped list or single resolver call; no batching across calls"},
    "contract_checks": {"mixed_boundary": boundary_status, "candidate_context_cancellation": cancellation_status, "baseline_context_cancellation": test_status["baseline"].get("TestCatalogCancellationContract", "not_run_expected_legacy_skip"), "test_status": test_status},
    "production_gate": gate_result,
    "cases": cases,
    "raw_samples_jsonl": str(raw_samples_path),
    "raw_go_logs": [item["log"] for item in command_records],
    "commands": command_records,
    "not_run": ["App/device end-to-end", "Swift/native caller execution", "HTTP/JS/tool runtime", "IOSActiveCatalog read/decode interval", "non-listed direct catalog.Resolve callers"],
  }
  if execution_error:
    report["error"] = execution_error
  write_json(output / "report.json", report)
  report["report_path"] = str(output / "report.json")
  return report, exit_code


def main() -> int:
  parser = argparse.ArgumentParser()
  parser.add_argument("--prepared-dir", type=Path)
  parser.add_argument("--baseline")
  parser.add_argument("--workloads", type=Path, default=WORKLOADS)
  parser.add_argument("--validate-only", action="store_true")
  parser.add_argument("--samples", type=int, default=DEFAULT_SAMPLES)
  parser.add_argument("--tiers", default="T2")
  parser.add_argument("--out-dir")
  parser.add_argument("--go", default="go")
  args = parser.parse_args()
  if args.samples < 1 or args.samples > 10000:
    print("blocked: --samples must be between 1 and 10000", file=sys.stderr)
    return 2
  try:
    if args.validate_only:
      print(json.dumps(validate_only(args), indent=2, sort_keys=True))
      return 0
    report, code = execute(args)
    print(json.dumps({"status": report["status"], "production_gate": report["production_gate"], "report": report["report_path"], "raw_samples": report["raw_samples_jsonl"]}, indent=2, sort_keys=True))
    return code
  except Exception as error:
    print(f"blocked: {error}", file=sys.stderr)
    return 2


if __name__ == "__main__":
  raise SystemExit(main())
