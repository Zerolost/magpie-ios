import json
import os
import re
import shutil
import statistics
import subprocess
import sys
import tempfile
from pathlib import Path
from typing import Any

base: str = '5b37cfe292b230df0303e008bf7016519becfc4f'
root: Path = Path.cwd()
device: str = sys.argv[1]
output: Path = root / 'build/full/tests/page-timing.json'
result: dict[str, Any] = {'baseline': base, 'revision': os.environ['GITHUB_SHA'], 'simulator': device, 'timing': 'XCUITest end-to-end seconds including taps, animations and accessibility waits', 'rss': 'peak sampled simulator Magpie process KiB, excludes WebContent'}
assert os.environ.get('GITHUB_ACTIONS') == 'true'
pins: dict[str,str] = {rev: subprocess.check_output(['git','show',rev+':UPSTREAM_SHA'],text=True).strip() for rev in (base,'HEAD')}
if any(not re.fullmatch('[0-9a-f]{40}', pin) for pin in pins.values()):
  raise RuntimeError('Invalid benchmark source revision')
if subprocess.check_output(['git','-C','build/upstream','rev-parse','HEAD'],text=True).strip()!=pins['HEAD']:
  raise RuntimeError('Benchmark candidate core is not the pinned checkout')
result['upstream'] = {'before': pins[base], 'after': pins['HEAD']}
result['core'] = 'Each revision uses its own pinned core'

def sample(rev: str, independent: bool) -> dict[str, Any]:
  with tempfile.TemporaryDirectory(dir=os.environ['RUNNER_TEMP']) as tmp:
    work: Path = Path(tmp)
    archive: Path = work / 'source.tar'
    sources: list[str] = ['Native', 'MagpieApp', 'MagpieShare', 'Tests', 'project-full.yml', 'CoreBridge', 'UPSTREAM_SHA']
    if 'MagpieWidgets' in subprocess.check_output(['git', 'show', rev + ':project-full.yml'], text=True):
      sources.append('MagpieWidgets')
    subprocess.run(['git', 'archive', '--output', str(archive), rev, *sources], check=True)
    subprocess.run(['tar', '-xf', str(archive)], cwd=work, check=True)
    (work / 'build/core').mkdir(parents=True)
    if rev == 'HEAD':
      shutil.copytree(root / 'build/core/MagpieCore.xcframework', work / 'build/core/MagpieCore.xcframework')
    else:
      upstream: Path = (root if pins[rev] == pins['HEAD'] else work) / 'build/upstream'
      env: dict[str,str] = dict(os.environ, UPSTREAM_DIR=str(upstream))
      subprocess.run(['bash', 'CoreBridge/build.sh', 'simulator'], cwd=work, env=env, check=True)
      if subprocess.check_output(['git','-C',str(upstream),'rev-parse','HEAD'],text=True).strip()!=pins[rev]:
        raise RuntimeError('Benchmark baseline core is not the pinned checkout')
      subprocess.run(['xcodebuild', '-create-xcframework', '-library', 'build/core/simulator/libMagpieCore.a', '-headers', 'build/core/include', '-output', 'build/core/MagpieCore.xcframework'], cwd=work, check=True)
    shutil.copyfile(root / 'ci/full/PageTiming.swift', work / 'Tests/UI/PageTiming.swift')
    gen: Path = Path(os.environ['RUNNER_TEMP']) / 'magpie-full-xcodegen/.build/release/xcodegen'
    subprocess.run([str(gen), 'generate', '--spec', 'project-full.yml'], cwd=work, check=True)
    cmd: list[str] = ['xcodebuild', 'test', '-project', 'MagpieFull.xcodeproj', '-scheme', 'MagpieFull', '-destination', f'platform=iOS Simulator,id={device}', '-configuration', 'Debug', '-derivedDataPath', 'Derived', '-parallel-testing-enabled', 'NO', '-only-testing:MagpieUITests/PageTiming/testPageTiming', 'CODE_SIGNING_ALLOWED=NO', 'CODE_SIGNING_REQUIRED=NO']
    log: Path = work / 'timing.log'
    rss: list[int] = []
    cpu: list[float] = []
    failures: list[list[str]] = []
    for attempt in (1, 2):
      rss.clear()
      cpu.clear()
      with log.open('wb') as stream:
        proc: subprocess.Popen = subprocess.Popen(cmd, cwd=work, stdout=stream, stderr=subprocess.STDOUT)
        while proc.poll() is None:
          try:
            proc.wait(timeout=0.5)
          except subprocess.TimeoutExpired:
            rows: str = subprocess.check_output(['ps', '-axww', '-o', 'rss=,%cpu=,comm='], text=True, env=dict(os.environ, LC_ALL='C'))
            for memory, percent in re.findall(r'^ *([0-9]+) +([0-9.]+) +.*?/Magpie\.app/Magpie$', rows, re.M):
              rss.append(int(memory))
              cpu.append(float(percent))
      text: str = log.read_text(errors='replace')
      line: re.Match | None = re.search(r'MAGPIE_TIMING (\{[^\n]*\})', text)
      if not proc.returncode and line:
        break
      failed: list[str] = [s[:400] for s in text.splitlines() if 'error:' in s][-8:]
      failures.append(failed)
      print(rev, attempt, failed, flush=True)
      if attempt == 2 or not any('PageTiming.swift:' in s and 'XCTAssert' in s for s in failed):
        raise RuntimeError(f'No valid timing for {rev}')
    stats: dict[str, Any] = json.loads(line[1])
    stats['failed_timing_attempts'] = failures
    assert stats['independent'] is independent and len(stats['open']) == len(stats['return']) == 4
    stats['warm_open_median'] = statistics.median(stats['open'][1:])
    stats['warm_return_median'] = statistics.median(stats['return'][1:])
    stats['peak_rss_kib'] = max(rss, default=None)
    stats['rss_samples'] = len(rss)
    if len(cpu) < 2:
      raise RuntimeError(f'Insufficient Magpie samples for {rev}')
    stats['rss_median_kib'] = statistics.median(rss)
    stats['cpu_median_percent'] = statistics.median(cpu)
    stats['cpu_peak_percent'] = max(cpu)
    stats['samples'] = {'rss_kib': rss, 'ps_cpu_percent': cpu}
    return stats

for label, revision, modern in [('before', base, True), ('after', 'HEAD', True)]:
  result[label] = sample(revision, modern)
  output.write_text(json.dumps(result, indent=2))
  print(label, result[label], flush=True)
