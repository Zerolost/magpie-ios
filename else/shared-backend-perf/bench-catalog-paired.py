from __future__ import annotations

import argparse
import hashlib
import json
import os
import platform
import statistics
import subprocess
import tempfile
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

root = Path(__file__).resolve().parents[2]
source = root / "build/core/source"
current_path = root / "CoreBridge/overlay/mobile_catalog.go"
default_workloads = root / "else/shared-backend-perf/catalog-workloads.json"
run_stamp = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")
default_run_dir = root / "else/shared-backend-perf/runs" / f"legacy-helper-{run_stamp}"
default_output = default_run_dir / "catalog-legacy-helper.json"
default_raw_log = default_run_dir / "go-test.jsonl"

DEPENDENCY_CLOSURE = {
  "mobile_catalog.go": (
    "IOSWindowPackages", "IOSCatalog.Resolve", "readIOSRegistry",
    "iosNPMRegistryMap.resolve", "newIOSCatalogResolver", "ResolveEntriesContext",
    "ResolveSpecContext",
  ),
  "mobile_install.go": (
    "iosNPMRegistryPath", "iosPackageBase", "iosPackageManifestAt", "iosNPMRegistryMap",
  ),
  "mobile_relocation.go": ("iosCurrentBundle",),
  "store.go": ("IsPath", "IsGit", "Name", "Target"),
}


def go_quote(value: str) -> str:
  return json.dumps(value)


def extract_go_function(source_text: str, marker: str) -> str:
  start = source_text.index(marker)
  brace = source_text.index("{", start)
  depth = 0
  state = "normal"
  index = brace
  while index < len(source_text):
    char = source_text[index]
    next_char = source_text[index + 1] if index + 1 < len(source_text) else ""
    if state == "normal":
      if char == '"':
        state = "string"
      elif char == "`":
        state = "raw"
      elif char == "'":
        state = "rune"
      elif char == "/" and next_char == "/":
        state = "line"
        index += 1
      elif char == "/" and next_char == "*":
        state = "block"
        index += 1
      elif char == "{":
        depth += 1
      elif char == "}":
        depth -= 1
        if depth == 0:
          return source_text[start:index + 1]
    elif state == "string":
      if char == "\\":
        index += 1
      elif char == '"':
        state = "normal"
    elif state == "raw":
      if char == "`":
        state = "normal"
    elif state == "rune":
      if char == "\\":
        index += 1
      elif char == "'":
        state = "normal"
    elif state == "line":
      if char == "\n":
        state = "normal"
    elif state == "block" and char == "*" and next_char == "/":
      state = "normal"
      index += 1
    index += 1
  raise ValueError(f"unterminated Go function: {marker}")



def git_file_at(revision: str, path: str) -> bytes:
  return subprocess.check_output(["git", "show", f"{revision}:{path}"], cwd=root)


def function_body(source_text: str, marker: str) -> str:
  return extract_go_function(source_text, marker)


def production_resolver_audit() -> dict[str, Any]:
  host = (root / "CoreBridge/overlay/mobile_host.go").read_text()
  plugins = function_body(host, "func mobilePlugins(")
  run_tool = function_body(host, "func mobileRunTool(")
  return {
    "mobilePlugins_calls_new_resolver": "newIOSCatalogResolver" in plugins,
    "mobileRunTool_calls_new_resolver": "newIOSCatalogResolver" in run_tool,
    "mobilePlugins_calls_legacy_batch": "IOSWindowPackages" in plugins,
    "mobileRunTool_calls_legacy_batch": "IOSWindowPackages" in run_tool,
    "production_entrypoints": ["mobilePlugins", "mobileRunTool"],
    "resolver": "newIOSCatalogResolver",
  }


def dependency_audit(revision: str, baseline_source: Path | None) -> dict[str, Any]:
  generated = source / "internal/plugin"
  rows: list[dict[str, Any]] = []
  for filename, symbols in DEPENDENCY_CLOSURE.items():
    generated_path = generated / filename
    baseline_path = baseline_source / "internal/plugin" / filename if baseline_source else None
    overlay_path = root / "CoreBridge/overlay" / filename
    revision_path = f"CoreBridge/overlay/{filename}"
    original = git_file_at(revision, revision_path) if overlay_path.is_file() else b""
    baseline_bytes = baseline_path.read_bytes() if baseline_path and baseline_path.is_file() else b""
    candidate_bytes = generated_path.read_bytes() if generated_path.is_file() else b""
    expected_sha = hashlib.sha256(original).hexdigest() if original else None
    rows.append({
      "generated_path": str(generated_path),
      "baseline_path": str(baseline_path) if baseline_path else None,
      "revision_path": revision_path if overlay_path.is_file() else "upstream/generated",
      "symbols": list(symbols),
      "revision_sha256": expected_sha,
      "baseline_sha256": hashlib.sha256(baseline_bytes).hexdigest() if baseline_bytes else None,
      "candidate_sha256": hashlib.sha256(candidate_bytes).hexdigest() if candidate_bytes else None,
      "baseline_matches_revision_overlay": bool(original) and baseline_bytes == original,
      "baseline_present": bool(baseline_bytes),
      "candidate_present": bool(candidate_bytes),
    })
  unsafe = [row["baseline_path"] or row["revision_path"] for row in rows if not row["baseline_present"] or (row["revision_sha256"] and not row["baseline_matches_revision_overlay"])]
  production = production_resolver_audit()
  return {
    "closure": rows,
    "unsafe_baseline_dependencies": unsafe,
    "baseline_safe": bool(baseline_source) and not unsafe,
    "production_resolver": production,
    "production_resolver_safe": production["mobilePlugins_calls_new_resolver"] and production["mobileRunTool_calls_new_resolver"] and not production["mobilePlugins_calls_legacy_batch"] and not production["mobileRunTool_calls_legacy_batch"],
  }


def require_isolated_baseline(audit: dict[str, Any], baseline_source: Path | None) -> None:
  if not audit["production_resolver_safe"]:
    raise SystemExit("blocked: production callers do not have the expected newIOSCatalogResolver shape")
  if not audit["baseline_safe"]:
    detail = ", ".join(audit["unsafe_baseline_dependencies"])
    source_hint = str(baseline_source) if baseline_source else "<missing --baseline-source>"
    raise SystemExit(f"blocked_baseline_contamination: {detail}; prepare a complete baseline source at {source_hint} before running the legacy helper diagnostic")


def load_profiles(path: Path) -> tuple[dict[str, Any], list[dict[str, Any]]]:
  manifest = json.loads(path.read_text())
  if manifest.get("schema") != 2 or not isinstance(manifest.get("profiles"), list):
    raise ValueError(f"unsupported workload manifest: {path}")
  cases: list[dict[str, Any]] = []
  required = (
    "id", "scale_tier", "implementation_difficulty", "active_npm", "active_git", "active_paths", "off_entries",
    "registry_noise", "manifest_bytes", "pairable", "performance_gate",
  )
  for profile in manifest["profiles"]:
    missing = [field for field in required if field not in profile]
    if missing:
      raise ValueError(f"profile {profile.get('id', '<unknown>')} missing {missing}")
    difficulty = manifest.get("implementation_difficulties", {}).get(profile["implementation_difficulty"])
    if not isinstance(difficulty, dict):
      raise ValueError(f"profile {profile['id']} has unknown implementation difficulty")
    for field in ("target_latency_decrease_percent", "max_p95_regression_percent", "max_allocation_regression_percent"):
      if field not in difficulty:
        raise ValueError(f"difficulty {profile['implementation_difficulty']} missing {field}")
    modes = profile.get("cache_modes", ["warm_registry"])
    for mode in modes:
      if mode not in ("warm_registry", "cold_registry"):
        raise ValueError(f"unknown cache mode {mode}")
      case = dict(profile)
      case["base_id"] = profile["id"]
      case["id"] = f"{profile['id']}__{mode}"
      case["mode"] = mode
      case.update({
        "target_latency_decrease_percent": difficulty["target_latency_decrease_percent"],
        "max_p95_regression_percent": difficulty["max_p95_regression_percent"],
        "max_allocation_regression_percent": difficulty["max_allocation_regression_percent"],
      })
      cases.append(case)
  if not cases:
    raise ValueError("workload manifest has no profiles")
  return manifest, cases


def profile_literal(profile: dict[str, Any]) -> str:
  return (
    "{id:" + go_quote(profile["id"]) +
    ", scaleTier:" + go_quote(profile["scale_tier"]) +
    ", difficulty:" + go_quote(profile["implementation_difficulty"]) +
    ", mode:" + go_quote(profile["mode"]) +
    f", npm:{int(profile['active_npm'])}, git:{int(profile['active_git'])}"
    f", paths:{int(profile['active_paths'])}, off:{int(profile['off_entries'])}"
    f", noise:{int(profile['registry_noise'])}, manifestBytes:{int(profile['manifest_bytes'])}"
    f", pairable:{str(bool(profile['pairable'])).lower()}"
    f", performanceGate:{str(bool(profile['performance_gate'])).lower()}"
    f", targetDecrease:{float(profile['target_latency_decrease_percent'])}" + "}"
  )


def go_harness(baseline_function: str, profiles: list[dict[str, Any]]) -> str:
  profile_code = ",\n".join(profile_literal(profile) for profile in profiles) + ","
  test = '''package plugin

import (
  "encoding/json"
  "fmt"
  "os"
  "path/filepath"
  "reflect"
  "runtime"
  "strings"
  "testing"
  "time"

  "github.com/yetone/magpie/internal/settings"
)

__BASELINE__

type catalogBenchProfile struct {
  id string
  scaleTier string
  difficulty string
  mode string
  npm int
  git int
  paths int
  off int
  noise int
  manifestBytes int
  pairable bool
  performanceGate bool
  targetDecrease float64
}

type catalogBenchFixture struct {
  entries []Entry
  want map[string]string
}

var catalogBenchProfiles = []catalogBenchProfile{
__PROFILES__
}

func catalogBenchManifest(name string, target int) []byte {
  prefix := fmt.Sprintf(`{"name":%q,"version":"1.0.0","description":"`, name)
  suffix := `"}`
  filler := target - len(prefix) - len(suffix)
  if filler < 0 {
    filler = 0
  }
  return []byte(prefix + strings.Repeat("x", filler) + suffix)
}

func catalogBenchFixtureFor(t *testing.T, p catalogBenchProfile) catalogBenchFixture {
  t.Helper()
  home := filepath.Join(t.TempDir(), "Containers/Data/Application/12345678-1234-1234-1234-123456789abc/Library/Application Support/Magpie/config")
  t.Setenv("XDG_CONFIG_HOME", home)
  t.Setenv("MAGPIE_IOS_GATEWAY", "1")
  base := filepath.Join(settings.Dir(), "ios-plugins")
  if err := os.MkdirAll(base, 0700); err != nil {
    t.Fatal(err)
  }
  mapping := iosNPMRegistryMap{Packages: map[string]string{}, Specs: map[string]string{}}
  entries := make([]Entry, 0, p.npm+p.git+p.paths+p.off)
  want := map[string]string{}
  slot := 1
  addPackage := func(name, spec string, git bool) {
    root := filepath.Join(base, fmt.Sprintf("bundle-%064x", slot))
    slot++
    if err := os.MkdirAll(root, 0700); err != nil {
      t.Fatal(err)
    }
    if err := os.WriteFile(filepath.Join(root, "package.json"), catalogBenchManifest(name, p.manifestBytes), 0600); err != nil {
      t.Fatal(err)
    }
    if git {
      mapping.Specs[spec] = root
    } else {
      mapping.Packages[name] = root
    }
    entries = append(entries, Entry{Spec: spec})
    want[spec] = root
  }
  for i := 0; i < p.npm; i++ {
    name := fmt.Sprintf("@bench/npm-%d", i)
    addPackage(name, name+"@1.0.0", false)
  }
  for i := 0; i < p.git; i++ {
    name := fmt.Sprintf("@bench/git-%d", i)
    addPackage(name, fmt.Sprintf("benchowner/repo-%d#v1", i), true)
  }
  for i := 0; i < p.paths; i++ {
    local := filepath.Join(t.TempDir(), fmt.Sprintf("local-%d.js", i))
    if err := os.WriteFile(local, []byte("export default {}\\n"), 0600); err != nil {
      t.Fatal(err)
    }
    spec := "file://" + local
    entries = append(entries, Entry{Spec: spec})
    want[spec] = local
  }
  for i := 0; i < p.off; i++ {
    entries = append(entries, Entry{Spec: fmt.Sprintf("@bench/off-%d@1.0.0", i), Off: true})
  }
  for i := 0; i < p.noise; i++ {
    name := fmt.Sprintf("@bench/noise-%d", i)
    root := filepath.Join(base, fmt.Sprintf("bundle-%064x", slot))
    slot++
    if err := os.MkdirAll(root, 0700); err != nil {
      t.Fatal(err)
    }
    if err := os.WriteFile(filepath.Join(root, "package.json"), catalogBenchManifest(name, p.manifestBytes), 0600); err != nil {
      t.Fatal(err)
    }
    mapping.Packages[name] = root
  }
  raw, err := json.MarshalIndent(mapping, "", "  ")
  if err != nil {
    t.Fatal(err)
  }
  if err := writeWhole(iosNPMRegistryPath(), raw); err != nil {
    t.Fatal(err)
  }
  return catalogBenchFixture{entries: entries, want: want}
}

func catalogBenchResetRegistry() {
  iosRegistry = iosRegistryReader{}
}

func catalogBenchCall(t *testing.T, f func() (map[string]string, error)) map[string]string {
  t.Helper()
  roots, err := f()
  if err != nil {
    t.Fatal(err)
  }
  return roots
}

func catalogBenchMeasure(t *testing.T, batch int, cold bool, f func() (map[string]string, error)) (int64, uint64, map[string]string) {
  t.Helper()
  runtime.GC()
  var before, after runtime.MemStats
  runtime.ReadMemStats(&before)
  var got map[string]string
  started := time.Now()
  for range batch {
    if cold {
      catalogBenchResetRegistry()
    }
    got = catalogBenchCall(t, f)
    runtime.KeepAlive(got)
  }
  elapsed := time.Since(started).Nanoseconds()
  runtime.ReadMemStats(&after)
  return elapsed / int64(batch), (after.TotalAlloc - before.TotalAlloc) / uint64(batch), got
}

func catalogBenchRun(t *testing.T, p catalogBenchProfile) {
  fixture := catalogBenchFixtureFor(t, p)
  before := func() (map[string]string, error) {
    return beforeIOSWindowPackages(fixture.entries)
  }
  after := func() (map[string]string, error) {
    return IOSWindowPackages(fixture.entries)
  }
  catalogBenchResetRegistry()
  oldFirst := catalogBenchCall(t, before)
  catalogBenchResetRegistry()
  newFirst := catalogBenchCall(t, after)
  if p.pairable {
    if !reflect.DeepEqual(oldFirst, newFirst) || !reflect.DeepEqual(oldFirst, fixture.want) {
      t.Fatalf("paired output mismatch: old=%v new=%v want=%v", oldFirst, newFirst, fixture.want)
    }
  } else if !reflect.DeepEqual(newFirst, fixture.want) {
    t.Fatalf("candidate contract mismatch: got=%v want=%v", newFirst, fixture.want)
  }
  packageCount := p.npm + p.git
  activeCount := packageCount + p.paths
  if activeCount < 1 {
    activeCount = 1
  }
  batch := 64 / activeCount
  if batch < 1 {
    batch = 1
  }
  cold := p.mode == "cold_registry"
  for index := -2; index < 12; index++ {
    var oldNS, newNS int64
    var oldAlloc, newAlloc uint64
    var oldLast, newLast map[string]string
    order := "AB"
    if index%2 != 0 {
      order = "BA"
    }
    if order == "AB" {
      oldNS, oldAlloc, oldLast = catalogBenchMeasure(t, batch, cold, before)
      newNS, newAlloc, newLast = catalogBenchMeasure(t, batch, cold, after)
    } else {
      newNS, newAlloc, newLast = catalogBenchMeasure(t, batch, cold, after)
      oldNS, oldAlloc, oldLast = catalogBenchMeasure(t, batch, cold, before)
    }
    equal := reflect.DeepEqual(oldLast, newLast)
    if index >= 0 {
      t.Logf("catalog-sample %s %s %s %s %d %d %s %d %d %d %d %d %d %t", p.id, p.scaleTier, p.difficulty, p.mode, index, batch, order, oldNS, newNS, oldAlloc, newAlloc, len(oldLast), len(newLast), equal)
    }
    if p.pairable && !equal {
      t.Fatalf("paired output changed in sample %d: old=%v new=%v", index, oldLast, newLast)
    }
    if !p.pairable && !reflect.DeepEqual(newLast, fixture.want) {
      t.Fatalf("candidate contract changed in sample %d: got=%v want=%v", index, newLast, fixture.want)
    }
  }
}

func TestCatalogPaired(t *testing.T) {
  for _, profile := range catalogBenchProfiles {
    profile := profile
    t.Run(profile.id, func(t *testing.T) {
      catalogBenchRun(t, profile)
    })
  }
}
'''
  return test.replace("__BASELINE__", baseline_function.replace("func IOSWindowPackages(", "func beforeIOSWindowPackages(", 1)).replace("__PROFILES__", profile_code)


def percentile(values: list[int], rank: int) -> float:
  return statistics.quantiles(values, n=100, method="inclusive")[rank - 1]


def main() -> None:
  parser = argparse.ArgumentParser()
  parser.add_argument("--workloads", type=Path, default=default_workloads)
  parser.add_argument("--output", type=Path, default=default_output)
  parser.add_argument("--raw-log", type=Path, default=default_raw_log)
  parser.add_argument("--baseline", default=os.environ.get("CATALOG_BENCH_BASELINE"))
  parser.add_argument("--baseline-source", type=Path)
  args = parser.parse_args()
  if not source.is_dir():
    raise SystemExit(f"missing generated Go source: {source}")
  if not current_path.is_file():
    raise SystemExit(f"missing candidate source: {current_path}")
  manifest, profiles = load_profiles(args.workloads)
  head = args.baseline or subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=root, text=True).strip()
  baseline_source = args.baseline_source.resolve() if args.baseline_source else None
  audit = dependency_audit(head, baseline_source)
  require_isolated_baseline(audit, baseline_source)
  baseline = subprocess.check_output(["git", "show", f"{head}:CoreBridge/overlay/mobile_catalog.go"], cwd=root, text=True)
  baseline_function = extract_go_function(baseline, "func IOSWindowPackages(")
  current = current_path.read_bytes()
  test = go_harness(baseline_function, profiles)
  with tempfile.TemporaryDirectory() as tmp:
    gofile = Path(tmp) / "catalog_paired_test.go"
    gofile.write_text(test)
    overlay = Path(tmp) / "overlay.json"
    target = source / "internal/plugin/catalog_paired_test.go"
    overlay.write_text(json.dumps({"Replace": {str(target): str(gofile), str(source / "internal/plugin/mobile_catalog.go"): str(current_path)}}))
    cmd = ["go", "test", "-vet=off", "-count=1", "-timeout=12m", "-tags=nogui", f"-overlay={overlay}", "-v", "-run", "^TestCatalogPaired$", "./internal/plugin"]
    proc = subprocess.run(cmd, cwd=source, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    print(proc.stdout)
    proc.check_returncode()
  rows: dict[str, list[dict[str, Any]]] = {}
  for line in proc.stdout.splitlines():
    if "catalog-sample " not in line:
      continue
    fields = line.split("catalog-sample ", 1)[1].split()
    if len(fields) != 14:
      raise ValueError(f"bad benchmark row: {line}")
    case_id, scale_tier, difficulty, mode, index, batch, order, old_ns, new_ns, old_alloc, new_alloc, old_count, new_count, equal = fields
    rows.setdefault(case_id, []).append({
      "index": int(index),
      "scale_tier": scale_tier,
      "implementation_difficulty": difficulty,
      "mode": mode,
      "batch": int(batch),
      "order": order,
      "baseline_ns": int(old_ns),
      "candidate_ns": int(new_ns),
      "baseline_alloc_bytes": int(old_alloc),
      "candidate_alloc_bytes": int(new_alloc),
      "baseline_result_count": int(old_count),
      "candidate_result_count": int(new_count),
      "output_equal": equal == "true",
    })
  expected = {profile["id"] for profile in profiles}
  if set(rows) != expected or any(len(samples) != 12 for samples in rows.values()):
    raise ValueError(f"missing or incomplete paired samples: expected={sorted(expected)} got={sorted(rows)}")
  cases: dict[str, dict[str, Any]] = {}
  profile_by_id = {profile["id"]: profile for profile in profiles}
  for case_id, samples in rows.items():
    old = [sample["baseline_ns"] for sample in samples]
    new = [sample["candidate_ns"] for sample in samples]
    old_alloc = [sample["baseline_alloc_bytes"] for sample in samples]
    new_alloc = [sample["candidate_alloc_bytes"] for sample in samples]
    old_p50 = statistics.median(old)
    new_p50 = statistics.median(new)
    old_p95 = percentile(old, 95)
    new_p95 = percentile(new, 95)
    old_alloc_p50 = statistics.median(old_alloc)
    new_alloc_p50 = statistics.median(new_alloc)
    profile = profile_by_id[case_id]
    pairable = bool(profile["pairable"])
    performance_gate = pairable and bool(profile["performance_gate"])
    target_decrease = float(profile["target_latency_decrease_percent"])
    max_p95_regression = float(profile["max_p95_regression_percent"])
    max_allocation_regression = float(profile["max_allocation_regression_percent"])
    latency_decrease = (100 * (old_p50 - new_p50) / old_p50) if old_p50 else None
    p95_regression = (100 * (new_p95 - old_p95) / old_p95) if old_p95 else None
    allocation_regression = (100 * (new_alloc_p50 - old_alloc_p50) / old_alloc_p50) if old_alloc_p50 else None
    cases[case_id] = {
      "base_profile": profile["base_id"],
      "scale_tier": profile["scale_tier"],
      "implementation_difficulty": profile["implementation_difficulty"],
      "cache_mode": profile["mode"],
      "pairable": pairable,
      "performance_gate": bool(profile["performance_gate"]),
      "target_latency_decrease_percent": target_decrease,
      "max_p95_regression_percent": max_p95_regression,
      "max_allocation_regression_percent": max_allocation_regression,
      "active_npm": profile["active_npm"],
      "active_git": profile["active_git"],
      "active_paths": profile["active_paths"],
      "off_entries": profile["off_entries"],
      "registry_noise": profile["registry_noise"],
      "manifest_bytes": profile["manifest_bytes"],
      "baseline_p50_ns": old_p50,
      "candidate_p50_ns": new_p50,
      "baseline_p95_ns": old_p95,
      "candidate_p95_ns": new_p95,
      "latency_decrease_percent_p50": latency_decrease if pairable else None,
      "latency_delta_ns_p50": new_p50 - old_p50,
      "latency_delta_ns_p95": new_p95 - old_p95,
      "p95_regression_percent": p95_regression if pairable else None,
      "baseline_alloc_p50_bytes": old_alloc_p50,
      "candidate_alloc_p50_bytes": new_alloc_p50,
      "allocation_regression_percent": allocation_regression if pairable else None,
      "output_equal_all_samples": all(sample["output_equal"] for sample in samples),
      "target_pass": performance_gate and latency_decrease is not None and latency_decrease >= target_decrease,
      "gate_pass": performance_gate and latency_decrease is not None and latency_decrease >= target_decrease and p95_regression is not None and p95_regression <= max_p95_regression and allocation_regression is not None and allocation_regression <= max_allocation_regression,
      "samples": samples,
    }
  try:
    workload_label = str(args.workloads.relative_to(root))
  except ValueError:
    workload_label = str(args.workloads)
  report = {
    "schema": 2,
    "generated_at_utc": datetime.now(timezone.utc).isoformat(),
    "baseline_commit": head,
    "candidate_commit": "working-tree",
    "baseline_method": "IOSWindowPackages body extracted from the selected baseline commit and renamed beforeIOSWindowPackages",
    "candidate_method": "working-tree CoreBridge/overlay/mobile_catalog.go IOSWindowPackages",
    "scope": "full IOSWindowPackages call including registry read/cache, package lookup, package-root validation, package.json stat/read/decode and result map construction",
    "sampling": "two warmups plus 12 AB/BA paired samples; batch=max(1, floor(64/active_entries)) and time/TotalAlloc normalized per call; warm_registry keeps the registry reader cache, cold_registry resets it per call while retaining the filesystem cache",
    "workload_manifest": workload_label,
    "workload_provenance": manifest.get("provenance", {}),
    "platform": {
      "system": platform.platform(),
      "machine": platform.machine(),
      "python": platform.python_version(),
      "go": subprocess.check_output(["go", "version"], cwd=source, text=True).strip(),
      "cpu_count": os.cpu_count(),
    },
    "baseline_source_sha256": hashlib.sha256(baseline_function.encode()).hexdigest(),
    "candidate_source_sha256": hashlib.sha256(current).hexdigest(),
    "cases": cases,
    "go_test_command": cmd,
    "go_test_output": proc.stdout,
  }
  args.output.parent.mkdir(parents=True, exist_ok=True)
  args.output.write_text(json.dumps(report, indent=2) + "\n")
  print(json.dumps({case_id: {"latency_decrease_percent_p50": value["latency_decrease_percent_p50"], "p95_regression_percent": value["p95_regression_percent"], "allocation_regression_percent": value["allocation_regression_percent"], "legacy_diagnostic_only": True, "gate_pass": value["gate_pass"]} for case_id, value in cases.items()}, indent=2))
  print(f"Raw paired report: {args.output}")


if __name__ == "__main__":
  main()
