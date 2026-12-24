from __future__ import annotations

import hashlib
import json
import math
import os
import re
import subprocess
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
PERF_DIR = ROOT / "else" / "shared-backend-perf"
WORKLOADS = PERF_DIR / "catalog-workloads.json"


def extract_go_function(source_text: str, marker: str) -> str:
  start = source_text.find(marker)
  if start < 0:
    raise ValueError(f"missing Go function {marker}")
  brace = source_text.find("{", start)
  if brace < 0:
    raise ValueError(f"missing Go body {marker}")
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
  raise ValueError(f"unterminated Go function {marker}")


def git_text(revision: str, path: str) -> str:
  return subprocess.check_output(["git", "show", f"{revision}:{path}"], cwd=ROOT, text=True)


def resolve_revision(revision: str) -> str:
  return subprocess.check_output(["git", "rev-parse", "--verify", f"{revision}^{{commit}}"], cwd=ROOT, text=True).strip()


def caller_contract_text(host: str, catalog: str, provider: str, side: str, source_hash: str) -> dict[str, Any]:
  plugins = extract_go_function(host, "func mobilePlugins(")
  run_tool = extract_go_function(host, "func mobileRunTool(")
  provider_method = extract_go_function(provider, "func (c *IOSCatalog) provider(")
  contract = {
    "side": side,
    "mobilePlugins_source_sha256": hashlib.sha256(plugins.encode()).hexdigest(),
    "mobileRunTool_source_sha256": hashlib.sha256(run_tool.encode()).hexdigest(),
    "mobilePlugins_reads_active_catalog": "IOSActiveCatalog()" in plugins,
    "mobileRunTool_reads_active_catalog": "IOSActiveCatalog()" in run_tool,
    "mobilePlugins_calls_new_resolver": "newIOSCatalogResolver" in plugins and "resolver.resolve(e)" in plugins,
    "mobileRunTool_calls_new_resolver": "newIOSCatalogResolver" in run_tool and "resolver.resolve(e)" in run_tool,
    "mobilePlugins_calls_legacy_provider": "catalog.provider(e)" in plugins,
    "mobileRunTool_calls_legacy_provider": "catalog.provider(e)" in run_tool,
    "provider_resolves_via_catalog": "c.Resolve(e.Spec)" in provider_method,
    "mobilePlugins_calls_window_helper": "IOSWindowPackages" in plugins,
    "mobileRunTool_calls_window_helper": "IOSWindowPackages" in run_tool,
    "mobilePlugins_checks_context": "ctx.Err()" in plugins,
    "mobileRunTool_checks_context": "ctx.Err()" in run_tool,
    "catalog_has_context_resolver": "func newIOSCatalogResolver(" in catalog and "func (r *iosCatalogResolver) resolve(" in catalog,
    "catalog_has_list_context_api": "func (c *IOSCatalog) ResolveEntriesContext(" in catalog,
    "catalog_has_single_context_api": "func (c *IOSCatalog) ResolveSpecContext(" in catalog,
    "catalog_has_legacy_resolve": "func (c *IOSCatalog) Resolve(" in catalog,
    "input_sha256": source_hash,
  }
  if side == "baseline":
    valid = (
      contract["mobilePlugins_reads_active_catalog"]
      and contract["mobileRunTool_reads_active_catalog"]
      and contract["mobilePlugins_calls_legacy_provider"]
      and contract["mobileRunTool_calls_legacy_provider"]
      and contract["provider_resolves_via_catalog"]
      and not contract["mobilePlugins_calls_new_resolver"]
      and not contract["mobileRunTool_calls_new_resolver"]
      and not contract["mobilePlugins_calls_window_helper"]
      and not contract["mobileRunTool_calls_window_helper"]
      and contract["catalog_has_legacy_resolve"]
      and not contract["catalog_has_context_resolver"]
    )
  elif side == "candidate":
    valid = (
      contract["mobilePlugins_reads_active_catalog"]
      and contract["mobileRunTool_reads_active_catalog"]
      and contract["mobilePlugins_calls_new_resolver"]
      and contract["mobileRunTool_calls_new_resolver"]
      and not contract["mobilePlugins_calls_legacy_provider"]
      and not contract["mobileRunTool_calls_legacy_provider"]
      and not contract["mobilePlugins_calls_window_helper"]
      and not contract["mobileRunTool_calls_window_helper"]
      and contract["mobilePlugins_checks_context"]
      and contract["mobileRunTool_checks_context"]
      and contract["catalog_has_context_resolver"]
      and contract["catalog_has_list_context_api"]
      and contract["catalog_has_single_context_api"]
    )
  else:
    raise ValueError(f"unknown source side {side}")
  contract["valid"] = bool(valid)
  if not valid:
    raise ValueError(f"blocked: {side} lacks its required production caller shape")
  return contract


def caller_contract(source_dir: Path, side: str) -> dict[str, Any]:
  package = source_dir / "internal" / "plugin"
  host_path = package / "mobile_host.go"
  catalog_path = package / "mobile_catalog.go"
  provider_path = package / "mobile_provider.go"
  if not all(path.is_file() for path in (host_path, catalog_path, provider_path)):
    raise ValueError(f"blocked: incomplete generated caller closure at {package}")
  return caller_contract_text(host_path.read_text(), catalog_path.read_text(), provider_path.read_text(), side, tree_sha256(source_dir))


def file_sha256(path: Path) -> str:
  digest = hashlib.sha256()
  with path.open("rb") as stream:
    for chunk in iter(lambda: stream.read(1024 * 1024), b""):
      digest.update(chunk)
  return digest.hexdigest()


def tree_sha256(root: Path) -> str:
  if not root.is_dir():
    raise ValueError(f"missing source tree {root}")
  records: list[tuple[str, Path]] = []
  for directory, dirnames, filenames in os.walk(root, followlinks=False):
    base = Path(directory)
    keep: list[str] = []
    for name in sorted(dirnames):
      path = base / name
      if path.is_symlink():
        records.append((path.relative_to(root).as_posix(), path))
      else:
        keep.append(name)
    dirnames[:] = keep
    for name in sorted(filenames):
      path = base / name
      records.append((path.relative_to(root).as_posix(), path))
  digest = hashlib.sha256()
  for relative, path in sorted(records):
    digest.update(relative.encode())
    digest.update(b"\0")
    if path.is_symlink():
      digest.update(b"L")
      digest.update(os.readlink(path).encode())
      digest.update(b"\0")
    elif path.is_file():
      digest.update(b"F")
      digest.update(bytes.fromhex(file_sha256(path)))
    else:
      digest.update(b"O")
  return digest.hexdigest()


def paths_sha256(root: Path, paths: list[str]) -> str:
  digest = hashlib.sha256()
  for relative in sorted(paths):
    path = root / relative
    digest.update(relative.encode())
    digest.update(b"\0")
    if path.is_dir():
      digest.update(bytes.fromhex(tree_sha256(path)))
    elif path.is_file():
      digest.update(bytes.fromhex(file_sha256(path)))
    else:
      raise ValueError(f"missing source input {path}")
  return digest.hexdigest()


def validate_workloads(path: Path) -> tuple[dict[str, Any], list[dict[str, Any]]]:
  try:
    manifest = json.loads(path.read_text())
  except (OSError, json.JSONDecodeError) as error:
    raise ValueError(f"invalid workload JSON {path}: {error}") from error
  if manifest.get("schema") != 2:
    raise ValueError("unsupported workload schema; expected schema 2")
  tiers = manifest.get("scale_tiers")
  difficulties = manifest.get("implementation_difficulties")
  profiles = manifest.get("profiles")
  if not isinstance(tiers, list) or not isinstance(difficulties, dict) or not isinstance(profiles, list):
    raise ValueError("workload manifest is missing tiers, difficulties or profiles")
  tier_ids = {item.get("id") for item in tiers if isinstance(item, dict)}
  if tier_ids != {"T0", "T1", "T2", "T3", "T4"}:
    raise ValueError("workload manifest must define T0 through T4")
  if set(difficulties) != {"D0", "D1", "D2", "D3", "D4"}:
    raise ValueError("workload manifest must define D0 through D4")
  for difficulty, values in difficulties.items():
    if not isinstance(values, dict):
      raise ValueError(f"invalid difficulty {difficulty}")
    for field in ("target_latency_decrease_percent", "max_p95_regression_percent", "max_allocation_regression_percent"):
      value = values.get(field)
      if isinstance(value, bool) or not isinstance(value, (int, float)) or not math.isfinite(value) or value < 0:
        raise ValueError(f"invalid {difficulty}.{field}")
    band = values.get("target_band")
    if not isinstance(band, str) or not band:
      raise ValueError(f"missing {difficulty}.target_band")
  ids: set[str] = set()
  expanded: list[dict[str, Any]] = []
  required = ("id", "scale_tier", "implementation_difficulty", "active_npm", "active_git", "active_paths", "off_entries", "registry_noise", "manifest_bytes", "cache_modes", "performance_gate")
  for profile in profiles:
    if not isinstance(profile, dict) or any(key not in profile for key in required):
      raise ValueError("profile is missing required fields")
    profile_id = profile["id"]
    if not isinstance(profile_id, str) or not re.fullmatch(r"[a-z0-9-]+", profile_id) or profile_id in ids:
      raise ValueError(f"invalid or duplicate profile id {profile_id}")
    ids.add(profile_id)
    if profile["scale_tier"] not in tier_ids or profile["implementation_difficulty"] not in difficulties:
      raise ValueError(f"unknown tier or difficulty for {profile_id}")
    for field in ("active_npm", "active_git", "active_paths", "off_entries", "registry_noise", "manifest_bytes"):
      value = profile[field]
      if isinstance(value, bool) or not isinstance(value, int) or value < 0:
        raise ValueError(f"invalid {profile_id}.{field}")
    if profile["manifest_bytes"] < 128:
      raise ValueError(f"manifest too small for {profile_id}")
    if not isinstance(profile["performance_gate"], bool) or not isinstance(profile.get("pairable"), bool):
      raise ValueError(f"invalid gate metadata for {profile_id}")
    modes = profile["cache_modes"]
    if not isinstance(modes, list) or not modes or any(mode not in ("warm_registry", "cold_registry") for mode in modes):
      raise ValueError(f"invalid cache modes for {profile_id}")
    difficulty = difficulties[profile["implementation_difficulty"]]
    for mode in modes:
      expanded.append({**profile, "base_id": profile_id, "mode": mode, "target_latency_decrease_percent": difficulty["target_latency_decrease_percent"], "max_p95_regression_percent": difficulty["max_p95_regression_percent"], "max_allocation_regression_percent": difficulty["max_allocation_regression_percent"]})
  gate = manifest.get("production_gate")
  if not isinstance(gate, dict):
    raise ValueError("missing production_gate")
  if gate.get("scale_tier") != "T2" or gate.get("implementation_difficulty") != "D4" or gate.get("profile_id") not in ids:
    raise ValueError("production gate must be a D4 T2 profile")
  if gate.get("profile_id") != "production-typical" or gate.get("resolver_kinds") != ["list", "single"]:
    raise ValueError("production gate must cover production-typical list and single probes")
  gate_modes = gate.get("cache_modes")
  if gate_modes != ["warm_registry", "cold_registry"]:
    raise ValueError("production gate must cover warm and cold registry modes")
  d4 = difficulties["D4"]
  if gate.get("target_latency_decrease_percent") != d4["target_latency_decrease_percent"]:
    raise ValueError("production gate target does not match D4")
  return manifest, expanded


def canonical_json_hash(value: Any) -> str:
  return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":")).encode()).hexdigest()
