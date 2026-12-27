from __future__ import annotations

import json
import math
import os
import subprocess
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
REPORT = ROOT / "build" / "acceptance" / "performance"
MOBILE = ROOT / "build" / "full" / "tests" / "bench-mobile.json"
CATALOG_REPORT = Path(os.environ.get("MAGPIE_CATALOG_REPORT", ""))
BUFFER_BASELINE = REPORT / "buffer-baseline.jsonl"
BUFFER_CANDIDATE = REPORT / "buffer-candidate.jsonl"
BUFFER_BASELINE_SOURCE = REPORT / "buffer-baseline-source.txt"
BUFFER_CANDIDATE_SOURCE = REPORT / "buffer-candidate-source.txt"
CATALOG_BASELINE_SOURCE = REPORT / "catalog-baseline-source.txt"
CATALOG_CANDIDATE_SOURCE = REPORT / "catalog-candidate-source.txt"
CATALOG_BASELINE_SHA = os.environ.get("MAGPIE_CATALOG_BASELINE", "").strip()
BUFFER_BASELINE_SHA = "094453baa896007a377244a54767fe91ba7e768a"


def candidate_sha() -> str:
  value = os.environ.get("GITHUB_SHA", "").strip()
  return value or subprocess.check_output(
      ["git", "rev-parse", "HEAD"], cwd=ROOT, text=True
  ).strip()


def load(path: Path) -> Any:
  if not path.is_file():
    raise SystemExit(f"missing performance evidence: {path}")
  return json.loads(path.read_text())


def check_samples(name: str, rows: Any, expected: int) -> None:
  if not isinstance(rows, list) or len(rows) != expected:
    raise SystemExit(f"{name}: expected {expected} raw samples, got {len(rows) if isinstance(rows, list) else type(rows).__name__}")
  rounds = [row[0] for row in rows if isinstance(row, list) and row]
  if rounds != list(range(expected)):
    raise SystemExit(f"{name}: incomplete sample rounds: {rounds}")
  for row in rows:
    if not isinstance(row, list) or len(row) < 6 or any(not isinstance(value, (int, float)) or not math.isfinite(float(value)) for value in row[:6]):
      raise SystemExit(f"{name}: malformed sample row: {row!r}")
    if row[1] <= 0 or row[2] < 0 or row[3] < 0 or row[4] < 0 or row[5] < 0:
      raise SystemExit(f"{name}: invalid timing/allocation values: {row!r}")


def read_jsonl(path: Path) -> dict[str, dict[str, Any]]:
  if not path.is_file():
    raise SystemExit(f"missing buffer benchmark evidence: {path}")
  values: list[dict[str, Any]] = []
  for line in path.read_text().splitlines():
    if not line.strip():
      continue
    item = json.loads(line)
    if not isinstance(item, dict):
      raise SystemExit(f"buffer benchmark line is not an object: {line}")
    values.append(item)
  names = [str(item.get("name", "")) for item in values]
  if names != ["repeated-prefix", "binary"]:
    raise SystemExit(f"buffer benchmark must contain repeated-prefix then binary, got {names}")
  result = {str(item["name"]): item for item in values}
  if len(result) != 2:
    raise SystemExit("buffer benchmark contains duplicate cases")
  for name, item in result.items():
    if item.get("n") != 4096 or item.get("m") != 96 or item.get("expected") != 4000:
      raise SystemExit(f"{name}: unexpected workload shape")
    raw = item.get("raw")
    if not isinstance(raw, list) or len(raw) != 21 or any(not math.isfinite(float(value)) or float(value) < 0 for value in raw):
      raise SystemExit(f"{name}: expected 21 non-negative timing samples")
    for field in ("p50_ms", "p95_ms", "ops_s"):
      value = item.get(field)
      if not isinstance(value, (int, float)) or not math.isfinite(float(value)) or value < 0:
        raise SystemExit(f"{name}: invalid {field}: {value!r}")
  return result


def main() -> None:
  revision = (ROOT / "UPSTREAM_SHA").read_text().strip()
  commit = candidate_sha()
  buffer_baseline = BUFFER_BASELINE_SHA
  mobile = load(MOBILE)
  if mobile.get("upstream") != revision or mobile.get("base_commit") != revision:
    raise SystemExit("bench-mobile baseline is not UPSTREAM_SHA")
  if mobile.get("candidate") != commit or mobile.get("parity") is not True:
    raise SystemExit("bench-mobile candidate or parity evidence is invalid")
  mobile_cases = mobile.get("cases")
  mobile_samples = mobile.get("samples")
  if not isinstance(mobile_cases, dict) or len(mobile_cases) != 8 or not isinstance(mobile_samples, dict):
    raise SystemExit("bench-mobile must contain exactly eight cases and raw samples")
  if set(mobile_samples) != set(mobile_cases):
    raise SystemExit("bench-mobile case/sample keys differ")
  for name in sorted(mobile_cases):
    check_samples(f"bench-mobile/{name}", mobile_samples.get(name), 12)
    case = mobile_cases[name]
    if not isinstance(case, dict) or not all(field in case for field in ("baseline", "production", "speedup", "reduction_pct")):
      raise SystemExit(f"bench-mobile/{name}: incomplete case summary")
    for field in ("speedup", "reduction_pct"):
      value = case[field]
      if not isinstance(value, (int, float)) or not math.isfinite(float(value)):
        raise SystemExit(f"bench-mobile/{name}: invalid {field}: {value!r}")
    for side in ("baseline", "production"):
      values = case[side]
      if not isinstance(values, dict) or not all(field in values for field in ("p50_ns", "mad_ns", "p50_allocated_bytes")):
        raise SystemExit(f"bench-mobile/{name}: incomplete {side} statistics")
      if any(not isinstance(values[field], (int, float)) or not math.isfinite(float(values[field])) or values[field] < 0 for field in ("p50_ns", "mad_ns", "p50_allocated_bytes")):
        raise SystemExit(f"bench-mobile/{name}: invalid {side} statistics")

  if not CATALOG_BASELINE_SHA:
    raise SystemExit("catalog baseline SHA was not provided")
  if not os.environ.get("MAGPIE_CATALOG_REPORT"):
    raise SystemExit("catalog production report path was not provided")
  catalog = load(CATALOG_REPORT)
  if catalog.get("status") != "passed":
    raise SystemExit(f"catalog production runner did not pass: {catalog.get('status')!r}")
  if catalog.get("baseline_revision") != CATALOG_BASELINE_SHA or catalog.get("candidate_revision") != commit:
    raise SystemExit("catalog production baseline or candidate revision is invalid")
  if catalog.get("upstream_sha") != revision:
    raise SystemExit("catalog production runner used a different UPSTREAM_SHA")
  if not CATALOG_BASELINE_SOURCE.is_file() or CATALOG_BASELINE_SOURCE.read_text().strip() != CATALOG_BASELINE_SHA:
    raise SystemExit("catalog baseline source evidence is missing or does not match the selected revision")
  if not CATALOG_CANDIDATE_SOURCE.is_file() or CATALOG_CANDIDATE_SOURCE.read_text().strip() != commit:
    raise SystemExit("catalog candidate source evidence is missing or does not match the candidate")

  expected_catalog_cases = {
      f"production-typical__{mode}__{kind}"
      for mode in ("warm_registry", "cold_registry")
      for kind in ("list", "single")
  }
  catalog_cases = catalog.get("cases")
  gate = catalog.get("production_gate")
  if not isinstance(catalog_cases, dict) or set(catalog_cases) != expected_catalog_cases:
    raise SystemExit("catalog production report does not contain the four T2 resolver cases")
  if not isinstance(gate, dict) or gate.get("status") != "passed" or gate.get("samples_per_side") != 200 or gate.get("p95_gate_min_samples") != 200:
    raise SystemExit("catalog production T2 gate did not pass with 200 samples per side")
  gate_cases = gate.get("cases")
  if not isinstance(gate_cases, list) or {item.get("case_id") for item in gate_cases if isinstance(item, dict)} != expected_catalog_cases:
    raise SystemExit("catalog production gate case evidence is incomplete")
  if any(not isinstance(item, dict) or item.get("status") != "passed" for item in gate_cases):
    raise SystemExit("one or more catalog production gate cases did not pass")
  for name in sorted(expected_catalog_cases):
    case = catalog_cases[name]
    if not isinstance(case, dict) or case.get("status") != "passed" or case.get("complete") is not True or case.get("result_equivalent_all_samples") is not True:
      raise SystemExit(f"catalog production/{name}: incomplete or non-equivalent samples")
    if case.get("baseline_samples") != 200 or case.get("candidate_samples") != 200:
      raise SystemExit(f"catalog production/{name}: expected 200 raw samples per side")
    for field in ("latency_decrease_percent", "p95_regression_percent", "allocation_regression_percent"):
      value = case.get(field)
      if not isinstance(value, (int, float)) or not math.isfinite(float(value)):
        raise SystemExit(f"catalog production/{name}: invalid {field}: {value!r}")
  source_hashes = catalog.get("source_hashes")
  if not isinstance(source_hashes, dict) or set(source_hashes) != {"baseline", "candidate"}:
    raise SystemExit("catalog production source hash evidence is incomplete")
  for side, hashes in source_hashes.items():
    if not isinstance(hashes, dict) or hashes.get("generated_closure_sha256_before") != hashes.get("generated_closure_sha256_after"):
      raise SystemExit(f"catalog production/{side}: materialized source changed during measurement")
  raw_samples_path = CATALOG_REPORT.parent / "raw-samples.jsonl"
  if not raw_samples_path.is_file():
    raise SystemExit("catalog production raw sample file is missing")
  raw_counts: dict[tuple[str, str, str, str], list[int]] = {}
  for line in raw_samples_path.read_text().splitlines():
    if not line.strip():
      continue
    sample = json.loads(line)
    if not isinstance(sample, dict):
      raise SystemExit("catalog production raw sample is not an object")
    key = (str(sample.get("profile_id")), str(sample.get("cache_mode")), str(sample.get("resolver_kind")), str(sample.get("side")))
    index = sample.get("sample_index")
    latency = sample.get("latency_ns")
    allocation = sample.get("alloc_bytes")
    if not isinstance(index, int) or not isinstance(latency, int) or latency <= 0 or not isinstance(allocation, int) or allocation < 0:
      raise SystemExit(f"catalog production raw sample is malformed: {sample!r}")
    raw_counts.setdefault(key, []).append(index)
  for case_name in expected_catalog_cases:
    _, mode, kind = case_name.split("__")
    for side in ("baseline", "candidate"):
      indexes = raw_counts.get(("production-typical", mode, kind, side), [])
      if indexes != list(range(200)):
        raise SystemExit(f"catalog production/{case_name}/{side}: incomplete raw sample rounds")

  baseline = read_jsonl(BUFFER_BASELINE)
  candidate = read_jsonl(BUFFER_CANDIDATE)
  if not BUFFER_BASELINE_SOURCE.is_file() or BUFFER_BASELINE_SOURCE.read_text().strip() != buffer_baseline:
    raise SystemExit("buffer baseline source evidence is missing or does not match the fixed baseline")
  if not BUFFER_CANDIDATE_SOURCE.is_file() or BUFFER_CANDIDATE_SOURCE.read_text().strip() != commit:
    raise SystemExit("buffer candidate source evidence is missing or does not match the candidate")
  speedups: dict[str, float] = {}
  for name in baseline:
    old = float(baseline[name]["p50_ms"])
    new = float(candidate[name]["p50_ms"])
    speedups[name] = old / new if new > 0 else math.inf

  summary = {
      "schema": 1,
      "suite": "performance-acceptance",
      "candidate": commit,
      "upstream": revision,
      "catalog_baseline": CATALOG_BASELINE_SHA,
      "catalog_gate": gate["status"],
      "buffer_baseline": buffer_baseline,
      "mobile_cases": len(mobile_cases),
      "catalog_cases": len(catalog_cases),
      "buffer_cases": sorted(candidate),
      "buffer_p50_speedup": speedups,
      "parity": True,
      "sample_contract": {"mobile_rounds": 12, "catalog_samples_per_side": 200, "buffer_rounds": 21},
  }
  (REPORT / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
  lines = [
      "## Performance acceptance",
      "",
      f"- Candidate: `{commit}`",
      f"- Pinned upstream baseline: `{revision}`",
      f"- Catalog baseline: `{CATALOG_BASELINE_SHA}`; production T2 gate: **{gate['status']}** with 200 samples per side",
      f"- Buffer baseline: `{buffer_baseline}`",
      f"- Library benchmark: **{len(mobile_cases)} / {len(mobile_cases)}** cases with parity and 12 paired rounds",
      f"- Catalog benchmark: **{len(catalog_cases)} / {len(catalog_cases)}** production-shaped resolver cases passed",
      "- Buffer benchmark: two workloads, 21 samples per side; p50 speedup is evidence, not a hosted-runner wall-clock gate.",
      "",
  ]
  for name, speedup in speedups.items():
    lines.append(f"  - `{name}` p50 baseline → candidate: **{speedup:.2f}×**")
  (REPORT / "summary.md").write_text("\n".join(lines) + "\n")
  print(json.dumps(summary, indent=2))


if __name__ == "__main__":
  main()
