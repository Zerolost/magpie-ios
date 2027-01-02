from typing import Any
from pathlib import Path
import hashlib
import json
import os
import plistlib
import struct
import re
import subprocess
import sys
import zipfile


def command(*args: str) -> str:
  return subprocess.check_output(args, text=True, stderr=subprocess.DEVNULL).strip()


def check_deployment(archive: zipfile.ZipFile, path: str, info: dict[str, Any]) -> None:
  if info.get('MinimumOSVersion') != '16.0':
    raise SystemExit(f'Unexpected deployment target in {path}')
  with archive.open(path) as binary:
    header: bytes = binary.read(32)
    magic, cpu, _, _, count, size = struct.unpack_from('<6I', header)
    if magic != 0xfeedfacf or cpu != 0x0100000c or size > 4 << 20:
      raise SystemExit(f'Expected a thin arm64 binary in {path}')
    commands: bytes = binary.read(size)
    offset: int = 0
    for _ in range(count):
      cmd, length = struct.unpack_from('<II', commands, offset)
      if length < 8 or offset + length > len(commands):
        raise SystemExit(f'Malformed load command in {path}')
      if cmd == 0x32 and length >= 24:
        platform, minimum = struct.unpack_from('<II', commands, offset + 8)
        if platform == 2 and minimum == 16 << 16:
          return
        break
      offset += length
  raise SystemExit(f'Missing iOS 16.0 device target in {path}')


def check_core(archive: zipfile.ZipFile, executable: str, revision: str) -> None:
  marker: bytes = f'ios-{revision[:12]}'.encode()
  tail: bytes = b''
  with archive.open(executable) as binary:
    while block := binary.read(262144):
      if marker in tail + block:
        return
      tail = block[-len(marker):]
  raise SystemExit('Missing pinned Go Core revision in the application executable')


def check_icons(archive: zipfile.ZipFile, root: str, app: dict[str, Any]) -> None:
  catalog: bytes = archive.read(root + 'Assets.car')
  for name in ('AppIcon', 'AppIconClassic', 'AppIconFruit', 'MagpieIconPreview', 'MagpieClassicPreview'):
    if name.encode() + b'\0' not in catalog:
      raise SystemExit(f'Missing {name} in Assets.car')
  for key, stem, suffix, size in (
    ('CFBundleIcons', 'AppIcon60x60', '@2x.png', 120),
    ('CFBundleIcons~ipad', 'AppIcon76x76', '@2x~ipad.png', 152)
  ):
    icons: dict[str, Any] = app.get(key, {})
    primary: dict[str, Any] = icons.get('CFBundlePrimaryIcon', {})
    if primary.get('CFBundleIconName') != 'AppIcon' or stem not in primary.get('CFBundleIconFiles', []):
      raise SystemExit(f'Missing primary icon in {key}')
    image: bytes = archive.read(root + stem + suffix)
    header: int = image.find(b'IHDR')
    if not image.startswith(b'\x89PNG\r\n\x1a\n') or header < 0 or image[header + 4:header + 12] != struct.pack('>II', size, size):
      raise SystemExit(f'Invalid {stem + suffix}')
    alternates: dict[str, Any] = icons.get('CFBundleAlternateIcons', {})
    for name in ('AppIconClassic', 'AppIconFruit'):
      if alternates.get(name, {}).get('CFBundleIconName') != name:
        raise SystemExit(f'Invalid {name} in {key}')


def main() -> None:
  ipa: Path = Path(sys.argv[1]).resolve()
  mode: str = sys.argv[2]
  if mode != 'unsigned' or not ipa.is_file():
    raise SystemExit('This pipeline accepts unsigned artifacts only')
  requested_bundle: str = os.environ.get('MAGPIE_BUNDLE_ID', 'com.magpie.client')
  with zipfile.ZipFile(ipa) as archive:
    names: list[str] = archive.namelist()
    if len(names) != len(set(names)):
      raise SystemExit('Duplicate paths in IPA')
    for name in names:
      pieces: list[str] = name.split('/')
      if name.startswith('/') or '..' in pieces or '\\' in name or not name.startswith('Payload/'):
        raise SystemExit('Unsafe IPA path')
      if any(part in {'signing', '.git', '.env', '_CodeSignature'} for part in pieces):
        raise SystemExit('Unexpected private data or signature in unsigned IPA')
      if name.endswith(('.p12', '.p8', '.key', '.keychain-db', '.mobileprovision', '.provisionprofile')):
        raise SystemExit('Unexpected certificate, keychain or profile in unsigned IPA')
    app_root: str = 'Payload/Magpie.app/'
    app: dict[str, Any] = plistlib.loads(archive.read(app_root + 'Info.plist'))
    executable: str = app_root + app['CFBundleExecutable']
    if executable not in names:
      raise SystemExit('Missing application executable')
    if app.get('CFBundleIdentifier') != requested_bundle:
      raise SystemExit('Built bundle identifier does not match MAGPIE_BUNDLE_ID')
    check_icons(archive, app_root, app)
    if 'public.zip-archive' not in json.dumps(app.get('CFBundleDocumentTypes', [])):
      raise SystemExit('Missing document registration for plugin archives')
    extension_root: str = app_root + 'PlugIns/MagpieShare.appex/'
    extension: dict[str, Any] = plistlib.loads(archive.read(extension_root + 'Info.plist'))
    extension_executable: str = extension_root + extension['CFBundleExecutable']
    if extension.get('CFBundleIdentifier') != requested_bundle + '.share' or extension_executable not in names:
      raise SystemExit('Missing embedded Magpie Share extension')
    check_deployment(archive, executable, app)
    check_deployment(archive, extension_executable, extension)
    widget_root: str = app_root + 'PlugIns/MagpieWidgets.appex/'
    widget: dict[str, Any] = plistlib.loads(archive.read(widget_root + 'Info.plist'))
    widget_binary: str = widget_root + 'MagpieWidgets'
    if widget.get('CFBundleIdentifier') != requested_bundle + '.widgets' or widget.get('CFBundleExecutable') != 'MagpieWidgets' or widget.get('NSExtension', {}).get('NSExtensionPointIdentifier') != 'com.apple.widgetkit-extension':
      raise SystemExit('Unexpected widget configuration')
    if any(widget.get(field) != app.get(field) for field in ('CFBundleVersion','CFBundleShortVersionString')) or not (archive.getinfo(widget_binary).external_attr >> 16) & 0o100:
      raise SystemExit('Invalid widget version or executable')
    check_deployment(archive, widget_binary, widget)
    revision: str = Path('UPSTREAM_SHA').read_text().strip()
    version: str = command('ruby', '-ryaml', '-e', 'puts YAML.load_file("project-full.yml").fetch("settings").fetch("base").fetch("MARKETING_VERSION")')
    if not version or app.get('CFBundleShortVersionString') != version:
      raise SystemExit('Application version differs from MagpieFull')
    check_core(archive, executable, revision)
    executable_size: int = archive.getinfo(executable).file_size
  source_commit: str = command('git', 'rev-parse', 'HEAD')
  if not all(re.fullmatch(r'[0-9a-f]{40}', value) for value in (revision, source_commit)):
    raise SystemExit('Invalid source revision')
  native_summary: dict[str, Any] = json.loads(Path('build/full/tests/summary.json').read_text())
  native_counts: dict[str, int] = {key: int(native_summary.get(field, 0)) for key, field in {'passed': 'passedTests', 'failed': 'failedTests', 'skipped': 'skippedTests'}.items()}
  plugin_summary: dict[str, Any] = json.loads(Path('build/full/tests/plugin-summary.json').read_text())
  if native_counts['passed'] < 58 or native_counts['failed'] or native_counts['skipped']:
    raise SystemExit('Native regression gate did not pass')
  required_plugins: set[str] = set(plugin_summary.get('required', []))
  if len(required_plugins) < 38 or not required_plugins.issubset(set(plugin_summary.get('tests', []))) or plugin_summary.get('bun_version') != '1.4.2' or plugin_summary.get('reference_scope') != 'TypeScript module loading and simple output only' or int(plugin_summary.get('passed', 0)) < 50 or plugin_summary.get('failed') or plugin_summary.get('skipped'):
    raise SystemExit('Local plugin and resource library regression gate did not pass')
  benchmark: dict[str, Any] = json.loads(Path('build/full/tests/bench-mobile.json').read_text())
  if benchmark.get('upstream') != revision or benchmark.get('base_commit') != revision or benchmark.get('candidate') != source_commit or benchmark.get('parity') is not True or len(benchmark.get('cases', {})) != 8:
    raise SystemExit('Algorithm benchmark evidence is incomplete or uses the wrong baseline')
  code_size: dict[str, Any] = json.loads(Path('build/full/tests/code-size.json').read_text())
  if code_size.get('baseline_commit') != '5b37cfe292b230df0303e008bf7016519becfc4f' or code_size.get('candidate_commit') != source_commit:
    raise SystemExit('Code size report uses the wrong comparison range')
  performance_dir: Path = Path('build/acceptance/performance')
  performance: dict[str, Any] = json.loads((performance_dir / 'summary.json').read_text())
  baseline: str = (performance_dir / 'catalog-baseline-source.txt').read_text().strip()
  if not re.fullmatch(r'[0-9a-f]{40}', baseline) or performance.get('catalog_baseline') != baseline or performance.get('candidate') != source_commit or performance.get('upstream') != revision:
    raise SystemExit('Unexpected performance baseline or candidate')
  if performance.get('catalog_gate') != 'passed' or performance.get('catalog_cases') != 4 or performance.get('parity') is not True or performance.get('sample_contract', {}).get('catalog_samples_per_side') != 200:
    raise SystemExit('Production catalog gate did not pass')
  sha: str = hashlib.sha256(ipa.read_bytes()).hexdigest()
  manifest: dict[str, Any] = {
    'schema': 1,
    'edition': 'extended' if os.environ.get('MAGPIE_IOS_PYTHON') == '1' else 'standard',
    'archive_bytes': ipa.stat().st_size,
    'minimum_ios': '16.0',
    'legacy_runtimes': [json.loads(Path(f'build/full/tests/{name}.json').read_text()) for name in ('legacy16','legacy17','legacy')],
    'app': 'Magpie',
    'share_extension': {'bundle_id': extension['CFBundleIdentifier'], 'embedded': True},
    'bundle_id': app['CFBundleIdentifier'],
    'version': app.get('CFBundleShortVersionString'),
    'build': app.get('CFBundleVersion'),
    'source_commit': source_commit,
    'upstream_repository': 'https://github.com/yetone/magpie',
    'upstream_commit': revision,
    'signing': 'unsigned',
    'directly_installable': False,
    'local_certificate_signing_required': True,
    'verification': {'native_simulator': native_counts, 'local_middleware_host': plugin_summary, 'algorithm_benchmark': benchmark, 'code_size': code_size, 'signed_device': False, 'remote_plugin_execution': 'not validated'},
    'project': 'MagpieFull',
    'ipa_bytes': ipa.stat().st_size,
    'executable_bytes': executable_size,
    'performance': performance,
    'sha256': sha,
    'xcode': command('xcodebuild', '-version'),
    'go': command('go', 'version'),
    'github_run_id': os.environ.get('GITHUB_RUN_ID'),
    'github_run_attempt': os.environ.get('GITHUB_RUN_ATTEMPT')
  }
  (ipa.parent / 'build-manifest.json').write_text(json.dumps(manifest, indent=2) + '\n')
  (ipa.parent / 'SHA256SUMS').write_text(f'{sha}  {ipa.name}\n')
  print('Validated unsigned IPA and wrote SHA-256 manifest; local signing is required')


if __name__ == '__main__':
  main()
