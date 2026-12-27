from __future__ import annotations

import argparse
import hashlib
import io
import json
import os
import shutil
import subprocess
import sys
import tarfile
from datetime import datetime, timezone
from pathlib import Path, PurePosixPath
from typing import Any

from catalog_perf_common import PERF_DIR, ROOT, WORKLOADS, caller_contract, caller_contract_text, git_text, paths_sha256, resolve_revision, tree_sha256, validate_workloads

SOURCE_INPUTS = ["CoreBridge", "UPSTREAM_SHA"]
CALLER_FILES = ("mobile_host.go", "mobile_catalog.go", "mobile_provider.go")


def utc_stamp() -> str:
  return datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")


def archive_bytes(revision: str) -> bytes:
  return subprocess.check_output(["git", "archive", "--format=tar", revision, "CoreBridge", "UPSTREAM_SHA"], cwd=ROOT)


def revision_contract(revision: str, side: str, archive_hash: str) -> dict[str, Any]:
  host = git_text(revision, "CoreBridge/overlay/mobile_host.go")
  catalog = git_text(revision, "CoreBridge/overlay/mobile_catalog.go")
  provider = git_text(revision, "CoreBridge/overlay/mobile_provider.go")
  return caller_contract_text(host, catalog, provider, side, archive_hash)


def validate_inputs(revision_arg: str, workloads: Path) -> dict[str, Any]:
  manifest, expanded = validate_workloads(workloads)
  revision = resolve_revision(revision_arg)
  archive = archive_bytes(revision)
  baseline_pin = git_text(revision, "UPSTREAM_SHA").strip()
  candidate_pin = (ROOT / "UPSTREAM_SHA").read_text().strip()
  if len(baseline_pin) != 40 or len(candidate_pin) != 40 or baseline_pin != candidate_pin:
    raise ValueError(f"blocked: baseline and candidate UPSTREAM_SHA differ: {baseline_pin} vs {candidate_pin}")
  baseline = revision_contract(revision, "baseline", hashlib.sha256(archive).hexdigest())
  candidate_hash = paths_sha256(ROOT, SOURCE_INPUTS)
  candidate = caller_contract_text(
    (ROOT / "CoreBridge/overlay/mobile_host.go").read_text(),
    (ROOT / "CoreBridge/overlay/mobile_catalog.go").read_text(),
    (ROOT / "CoreBridge/overlay/mobile_provider.go").read_text(),
    "candidate",
    candidate_hash,
  )
  return {
    "status": "validated_only",
    "measurement": "not-run",
    "baseline_revision": revision,
    "upstream_sha": baseline_pin,
    "workload_schema": manifest["schema"],
    "profile_count": len(manifest["profiles"]),
    "expanded_profile_modes": len(expanded),
    "baseline_contract": baseline,
    "candidate_contract": candidate,
    "source_materialized": False,
  }


def extract_git_archive(data: bytes, destination: Path) -> None:
  destination.mkdir(parents=True, exist_ok=False)
  with tarfile.open(fileobj=io.BytesIO(data), mode="r:") as archive:
    for member in archive.getmembers():
      name = PurePosixPath(member.name)
      if name.is_absolute() or ".." in name.parts or not name.parts or name.parts[0] not in ("CoreBridge", "UPSTREAM_SHA"):
        raise ValueError(f"unsafe baseline archive path {member.name}")
      target = destination.joinpath(*name.parts)
      if member.isdir():
        target.mkdir(parents=True, exist_ok=True)
        continue
      if not member.isfile():
        raise ValueError(f"unsupported baseline archive member {member.name}")
      target.parent.mkdir(parents=True, exist_ok=True)
      stream = archive.extractfile(member)
      if stream is None:
        raise ValueError(f"cannot read baseline archive member {member.name}")
      target.write_bytes(stream.read())
      target.chmod(member.mode & 0o777)


def copy_candidate(destination: Path) -> None:
  destination.mkdir(parents=True, exist_ok=False)
  shutil.copytree(ROOT / "CoreBridge", destination / "CoreBridge", symlinks=True)
  shutil.copyfile(ROOT / "UPSTREAM_SHA", destination / "UPSTREAM_SHA")


def write_json(path: Path, value: Any) -> None:
  path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n")


def run_prepare(stage: Path, upstream: Path, log_path: Path, side: str) -> None:
  command = [sys.executable, "-B", "CoreBridge/prepare.py", "--source", str(upstream)]
  process = subprocess.run(command, cwd=stage, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
  log_path.write_text(process.stdout)
  if process.returncode != 0:
    raise ValueError(f"blocked: isolated prepare failed in {stage.name}; see {log_path}")
  source = stage / "build" / "core" / "source"
  if not source.is_dir():
    raise ValueError(f"blocked: prepare did not produce {source}")
  for filename in CALLER_FILES:
    original = stage / "CoreBridge" / "overlay" / filename
    generated = source / "internal" / "plugin" / filename
    if not original.is_file() or not generated.is_file():
      raise ValueError(f"blocked: generated source does not contain staged caller {filename}")
    original_bytes = original.read_bytes()
    generated_bytes = generated.read_bytes()
    expected: bytes = original_bytes
    if side == "baseline" and filename == "mobile_host.go":
      wrapper: str = json.dumps(original.with_name('bun_compat.js').read_text(), ensure_ascii=False)
      expected += ('\nconst mobileWrapper = ' + wrapper + '\n').encode()
    if filename == "mobile_provider.go":
      marker: bytes = b'if _, only := Middleware(spec); only {'
      guard: bytes = b'if w, only := Window(spec); w != nil && (only || w.Page != nil && w.Page.Service != nil) { return "", false }\n\t'
      if side == "candidate":
        guard = b'if w, only := Window(spec); w != nil && (only || w.Page != nil && w.Page.Service != nil && !IOSHostedModule(spec)) { return "", false }\n\t'
      if original_bytes.count(marker) != 1:
        raise ValueError(f"unexpected {side} provider guard")
      expected = original_bytes.replace(marker, guard + marker)
    if generated_bytes != expected:
      raise ValueError(f"blocked: generated source does not match staged caller input {filename} for {side}")


def output_path(value: str | None) -> Path:
  requested = Path(value) if value else PERF_DIR / "runs" / f"catalog-sources-{utc_stamp()}"
  path = requested if requested.is_absolute() else ROOT / requested
  path = path.resolve()
  protected = (ROOT / "build", ROOT / "CoreBridge", ROOT / "Native")
  if any(path == item or item in path.parents for item in protected):
    raise ValueError(f"refusing source preparation output inside protected source tree: {path}")
  if path == ROOT or ROOT in path.parents:
    if path == ROOT or ROOT / "CoreBridge" in path.parents:
      raise ValueError(f"refusing source preparation output in repository source: {path}")
  if path.exists():
    raise ValueError(f"output already exists; refusing overwrite: {path}")
  return path


def prepare(args: argparse.Namespace) -> dict[str, Any]:
  preflight = validate_inputs(args.baseline, args.workloads.resolve())
  revision = preflight["baseline_revision"]
  upstream_sha = preflight["upstream_sha"]
  output = output_path(args.out_dir)
  output.parent.mkdir(parents=True, exist_ok=True)
  output.mkdir(exist_ok=False)
  manifest_path = output / "prepared.json"
  record: dict[str, Any] = {
    "schema": 1,
    "status": "preparing",
    "created_at_utc": datetime.now(timezone.utc).isoformat(),
    "baseline_revision": revision,
    "candidate_revision": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
    "prepared_dir": str(output),
    "candidate_kind": "working-tree CoreBridge plus UPSTREAM_SHA snapshot",
    "upstream_sha": upstream_sha,
    "workload_manifest": str(args.workloads.resolve()),
    "workload_manifest_sha256": hashlib.sha256(args.workloads.read_bytes()).hexdigest(),
    "source_inputs": {},
    "generated_sources": {},
    "caller_contracts": {},
    "isolation": {
      "baseline_stage": str(output / "inputs" / "baseline"),
      "candidate_stage": str(output / "inputs" / "candidate"),
      "upstream_checkout": str(output / "upstream"),
      "main_build_core_source_touched": False,
      "current_pointer_written": False,
    },
  }
  write_json(manifest_path, record)
  try:
    inputs = output / "inputs"
    inputs.mkdir()
    baseline_stage = inputs / "baseline"
    candidate_stage = inputs / "candidate"
    extract_git_archive(archive_bytes(revision), baseline_stage)
    copy_candidate(candidate_stage)
    for label, stage in (("baseline", baseline_stage), ("candidate", candidate_stage)):
      record["source_inputs"][label] = {
        "tree_sha256": paths_sha256(stage, SOURCE_INPUTS),
        "upstream_sha": (stage / "UPSTREAM_SHA").read_text().strip(),
        "corebridge_path": str(stage / "CoreBridge"),
      }
    if record["source_inputs"]["baseline"]["upstream_sha"] != record["source_inputs"]["candidate"]["upstream_sha"]:
      raise ValueError("blocked: isolated source snapshots have different pinned upstream revisions")
    shared_upstream = ROOT / "build" / "upstream"
    shared_revision = ""
    if shared_upstream.is_dir():
      try:
        shared_revision = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=shared_upstream, text=True, stderr=subprocess.DEVNULL).strip()
      except subprocess.CalledProcessError:
        shared_revision = ""
    upstream = shared_upstream if shared_revision == upstream_sha else output / "upstream"
    record["isolation"]["upstream_checkout"] = str(upstream)
    record["isolation"]["upstream_read_only"] = upstream == shared_upstream
    run_prepare(baseline_stage, upstream, output / "prepare-baseline.log", "baseline")
    run_prepare(candidate_stage, upstream, output / "prepare-candidate.log", "candidate")
    for label, stage in (("baseline", baseline_stage), ("candidate", candidate_stage)):
      source = stage / "build" / "core" / "source"
      contract = caller_contract(source, label)
      prep_manifest = json.loads((stage / "build" / "core-preparation.json").read_text())
      if prep_manifest.get("revision") != upstream_sha or prep_manifest.get("tags") != ["nogui"]:
        raise ValueError(f"blocked: {label} materialized a different upstream or tag set")
      record["generated_sources"][label] = {
        "root": str(source),
        "closure_sha256": tree_sha256(source),
        "catalog_sha256": hashlib.sha256((source / "internal/plugin/mobile_catalog.go").read_bytes()).hexdigest(),
        "caller_sha256": hashlib.sha256((source / "internal/plugin/mobile_host.go").read_bytes()).hexdigest(),
        "go_mod_sha256": hashlib.sha256((source / "go.mod").read_bytes()).hexdigest(),
        "prep_manifest": prep_manifest,
      }
      record["caller_contracts"][label] = contract
    record["status"] = "prepared"
    record["prepared_at_utc"] = datetime.now(timezone.utc).isoformat()
    write_json(manifest_path, record)
    return record
  except Exception as error:
    record["status"] = "blocked"
    record["blocked_reason"] = str(error)
    record["blocked_at_utc"] = datetime.now(timezone.utc).isoformat()
    write_json(manifest_path, record)
    raise


def main() -> int:
  parser = argparse.ArgumentParser()
  parser.add_argument("--baseline", default="HEAD")
  parser.add_argument("--workloads", type=Path, default=WORKLOADS)
  parser.add_argument("--out-dir")
  parser.add_argument("--validate-only", action="store_true")
  args = parser.parse_args()
  try:
    if args.validate_only:
      result = validate_inputs(args.baseline, args.workloads.resolve())
      print(json.dumps(result, indent=2, sort_keys=True))
      return 0
    result = prepare(args)
    print(json.dumps({"status": result["status"], "prepared_dir": result["prepared_dir"], "manifest": str(Path(result["prepared_dir"]) / "prepared.json"), "baseline_revision": result["baseline_revision"], "upstream_sha": result["upstream_sha"], "closure_sha256": {key: value["closure_sha256"] for key, value in result["generated_sources"].items()}}, indent=2))
    return 0
  except Exception as error:
    print(f"blocked: {error}", file=sys.stderr)
    return 2


if __name__ == "__main__":
  raise SystemExit(main())
