#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

REPORT="build/acceptance/performance"
mkdir -p "$REPORT" build/full/tests

export GITHUB_ACTIONS="${GITHUB_ACTIONS:-true}"
export GITHUB_SHA="${GITHUB_SHA:-$(git rev-parse HEAD)}"

requested_baseline="${CATALOG_BASELINE:-HEAD^}"
if [[ "${GITHUB_EVENT_NAME:-}" == push && "$requested_baseline" =~ ^0+$ ]]; then
  requested_baseline=HEAD^
fi
catalog_baseline="$(git rev-parse --verify --end-of-options "${requested_baseline}^{commit}")"
export MAGPIE_CATALOG_BASELINE="$catalog_baseline"
printf '%s\n' "$catalog_baseline" > "$REPORT/catalog-baseline-requested.txt"
printf '%s\n' "$GITHUB_SHA" > "$REPORT/catalog-candidate-source.txt"

run_key="${GITHUB_RUN_ID:-local}-${GITHUB_RUN_ATTEMPT:-1}-${BASHPID:-$$}"
catalog_sources="else/shared-backend-perf/runs/ci-catalog-sources-${run_key}"
catalog_output="else/shared-backend-perf/runs/ci-catalog-production-${run_key}"

printf 'Running library algorithm benchmark\n'
python3 ci/full/bench-mobile.py 2>&1 | tee "$REPORT/bench-mobile.log"

printf 'Validating catalog baseline caller shape for %s\n' "$catalog_baseline"
if ! python3 else/shared-backend-perf/prepare-catalog-sources.py \
  --baseline "$catalog_baseline" \
  --validate-only > "$REPORT/catalog-baseline-validation.log" 2>&1; then
  fallback_baseline="${MAGPIE_CATALOG_FALLBACK:-097e5c49c4847d0c11bed01ef95fa6506d871a23}"
  fallback_baseline="$(git rev-parse --verify --end-of-options "${fallback_baseline}^{commit}")"
  printf 'Requested catalog baseline is not a compatible legacy caller; using fallback %s\n' "$fallback_baseline"
  python3 else/shared-backend-perf/prepare-catalog-sources.py \
    --baseline "$fallback_baseline" \
    --validate-only > "$REPORT/catalog-fallback-validation.log" 2>&1
  catalog_baseline="$fallback_baseline"
  export MAGPIE_CATALOG_BASELINE="$catalog_baseline"
fi
printf '%s\n' "$catalog_baseline" > "$REPORT/catalog-baseline-source.txt"

printf 'Preparing isolated catalog sources from %s\n' "$catalog_baseline"
python3 else/shared-backend-perf/prepare-catalog-sources.py \
  --baseline "$catalog_baseline" \
  --out-dir "$catalog_sources" 2>&1 | tee "$REPORT/catalog-prepare.log"

printf 'Running production-shaped catalog resolver benchmark\n'
GOTOOLCHAIN=local python3 else/shared-backend-perf/check-catalog-production.py \
  --prepared-dir "$catalog_sources" \
  --baseline "$catalog_baseline" \
  --samples 200 \
  --tiers T2 \
  --out-dir "$catalog_output" 2>&1 | tee "$REPORT/catalog-production.log"
export MAGPIE_CATALOG_REPORT="$catalog_output/report.json"

printf 'Running byte-search baseline benchmark\n'
printf '%s\n' 094453baa896007a377244a54767fe91ba7e768a > "$REPORT/buffer-baseline-source.txt"
printf '%s\n' "$GITHUB_SHA" > "$REPORT/buffer-candidate-source.txt"
node ci/full/bench-buffer.mjs 094453baa896007a377244a54767fe91ba7e768a | tee "$REPORT/buffer-baseline.jsonl"

printf 'Running byte-search candidate benchmark\n'
node ci/full/bench-buffer.mjs | tee "$REPORT/buffer-candidate.jsonl"

python3 ci/acceptance/verify-performance.py | tee "$REPORT/verification.log"

if [[ -n "${GITHUB_STEP_SUMMARY:-}" ]]; then
  cat "$REPORT/summary.md" >> "$GITHUB_STEP_SUMMARY"
fi
