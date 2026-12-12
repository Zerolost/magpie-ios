from typing import Any
from pathlib import Path
import hashlib
import json
import os
import plistlib
import re
import subprocess
import sys
import zipfile


def command(*args: str) -> str:
  return subprocess.check_output(args, text=True, stderr=subprocess.DEVNULL).strip()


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
    if not app.get('CFBundleIcons') and not app.get('CFBundleIconName'):
      raise SystemExit('Missing compiled application icon metadata')
  revision: str = Path('UPSTREAM_SHA').read_text().strip()
  source_commit: str = command('git', 'rev-parse', 'HEAD')
  if not all(re.fullmatch(r'[0-9a-f]{40}', value) for value in (revision, source_commit)):
    raise SystemExit('Invalid source revision')
  sha: str = hashlib.sha256(ipa.read_bytes()).hexdigest()
  manifest: dict[str, Any] = {
    'schema': 1,
    'app': 'Magpie',
    'bundle_id': app['CFBundleIdentifier'],
    'version': app.get('CFBundleShortVersionString'),
    'build': app.get('CFBundleVersion'),
    'source_commit': source_commit,
    'upstream_repository': 'https://github.com/yetone/magpie',
    'upstream_commit': revision,
    'signing': 'unsigned',
    'directly_installable': False,
    'local_certificate_signing_required': True,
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
