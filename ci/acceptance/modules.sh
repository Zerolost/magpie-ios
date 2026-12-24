#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

REPORT="$ROOT/build/acceptance/modules"
LOG="$REPORT/go-test.jsonl"
mkdir -p "$REPORT"
test -d "$ROOT/build/core/source"

action_sha="${GITHUB_SHA:-$(git rev-parse HEAD)}"
test -n "$action_sha"

TEST_REGEX='^(TestIOSNode22|TestIOSNPMNode22|TestIOSNPMFS|TestIOSProcessNextTick|TestIOSWorkerPathWin32|TestIOSNPMNodePath|TestMobileProvider|TestIOSVMTraeP256GenerationPEMPersistenceSigning)'

printf 'Running module acceptance selector: %s\n' "$TEST_REGEX"
printf 'Generated source: %s\n' "$ROOT/build/core/source"

cd "$ROOT/build/core/source"
set +e
go test -json -count=1 -timeout 10m -tags nogui \
  -run "$TEST_REGEX" ./internal/plugin 2>&1 | tee "$LOG"
go_status=${PIPESTATUS[0]}
set -e
if [[ "$go_status" -ne 0 ]]; then
  printf 'go test failed with status %s\n' "$go_status" >&2
  exit "$go_status"
fi

python3 - "$LOG" "$REPORT" "$action_sha" "$TEST_REGEX" <<'PY'
from __future__ import annotations

import json
import sys
from pathlib import Path
from typing import Any

log_path = Path(sys.argv[1])
report = Path(sys.argv[2])
action_sha = sys.argv[3]
selector = sys.argv[4]

required = [
    "TestMobileProviderHTTPModules",
    "TestMobileProviderHTTP2AndDNS",
    "TestIOSNode22ReadlineDifferential",
    "TestIOSNode22ExtraBuiltinsDifferential",
    "TestIOSNode22ExportsDifferential",
    "TestIOSNode22CoreModuleDifferential",
    "TestIOSNode22BuiltinInventoryMainWorkerDifferential",
    "TestIOSNode22LowCostBuiltinsDifferential",
    "TestIOSNode22DiagnosticsChannelPerfHooksDifferential",
    "TestIOSNode22PackageImportsDifferential",
    "TestIOSNode22PackageTargetArrayDifferential",
    "TestIOSNode22PackageSelfReferenceDifferential",
    "TestIOSNPMNode22StreamPipelineDifferential",
    "TestIOSNPMNode22StreamUnsupportedShape",
    "TestIOSNPMNode22TransformEndPropagation",
    "TestIOSNPMNode22StreamBackpressureDrainDifferential",
    "TestIOSNode22FSPromisesOperationsDifferential",
    "TestIOSNode22FSPromisesCPDifferential",
    "TestIOSNode22FSCPSyncDifferential",
    "TestIOSNPMFSCPSyncRejectsSymlinkSource",
    "TestIOSNPMFSCPSyncSandboxAndUnsupportedOptions",
    "TestIOSNPMFSPromisesEncodingMatrix",
    "TestIOSNPMFSPromisesErrorsAndSandbox",
    "TestIOSNPMFSPromisesQuota",
    "TestIOSNPMFSPromisesConcurrentAtomicUpdates",
    "TestIOSNode22FSUtimesDifferential",
    "TestIOSNPMFSUtimesErrorsAndSandbox",
    "TestIOSNPMFSUtimesDatePrecision",
    "TestIOSNode22ProcessNextTickExitCodeDifferential",
    "TestIOSProcessNextTickCallbackExceptionIsolation",
    "TestIOSProcessNextTickWorkerCallbackException",
    "TestIOSWorkerPathWin32BuiltinBoundary",
    "TestIOSNPMNodePathPosixAndWin32",
    "TestMobileProviderFetchRetriesEmptySuccessfulResponseOnce",
    "TestMobileProviderFetchRetryEmptySuccessIsBounded",
    "TestMobileProviderFetchRetryEmptySuccessHonorsCancellation",
    "TestMobileProviderCustomLoaderFetchRetriesEmptyResponse",
    "TestIOSVMTraeP256GenerationPEMPersistenceSigning",
]

events: list[dict[str, Any]] = []
for raw in log_path.read_text(errors="replace").splitlines():
    if not raw.startswith("{"):
        continue
    try:
        item = json.loads(raw)
    except json.JSONDecodeError:
        continue
    if isinstance(item, dict):
        events.append(item)

results: dict[str, str] = {}
for event in events:
    name = event.get("Test")
    action = event.get("Action")
    if isinstance(name, str) and isinstance(action, str) and action in {"pass", "fail", "skip"}:
        results[name] = action

missing = [name for name in required if results.get(name) != "pass"]
rejected = sorted(
    (name, action)
    for name, action in results.items()
    if name in required and action != "pass"
)
if missing or rejected:
    raise SystemExit(f"module acceptance incomplete: missing/non-passing={missing}; rejected={rejected}")

summary = {
    "schema": 1,
    "suite": "module-acceptance",
    "candidate": action_sha,
    "selector": selector,
    "package": "./internal/plugin",
    "tags": ["nogui"],
    "required": required,
    "passed": required,
    "failed": [],
    "skipped": [],
    "count": len(required),
}
(report / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
(report / "summary.md").write_text(
    "## Module acceptance\n\n"
    f"- Candidate: `{action_sha}`\n"
    f"- Package: `{summary['package']}` (`{' '.join(summary['tags'])}`)\n"
    f"- Passed: **{len(required)} / {len(required)}** required tests\n"
    "- Node 22 differential probes ran in the main runtime and Worker where applicable.\n"
)
print(json.dumps(summary, indent=2))
PY

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  cat "$REPORT/summary.md" >> "$GITHUB_STEP_SUMMARY"
fi
