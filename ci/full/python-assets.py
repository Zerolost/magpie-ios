from __future__ import annotations

import hashlib
import os
import sys
import tempfile
from pathlib import Path
from zipfile import ZipFile

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parents[2] / 'CoreBridge'))
import mobile_python as python

WASM_DIGEST = 'ad99decb567fd4e7c2c8b14a1dbf2d3d019721cede311027b11c59645a7e802e'


def verify(root: Path) -> None:
  plugin = root / 'internal/plugin'
  package = plugin / 'mobile_python.zip'
  disabled = plugin / 'ios_python_disabled.go'
  bound = (root / 'go.mod').read_text() + (root / 'go.sum').read_text()
  if os.environ.get('MAGPIE_IOS_PYTHON') != '1':
    if package.exists() or list(plugin.glob('mobile_python*.go')) or python.MODULE in bound or 'runPython(' not in disabled.read_text():
      raise ValueError('Unexpected Python dependency in standard build')
    print('Standard build has no Python runtime, archive or wazero dependency')
    return
  if disabled.exists() or python.MODULE not in bound or '//go:embed mobile_python.zip' not in (plugin / 'mobile_python_assets.go').read_text():
    raise ValueError('Missing Python binding in full build')
  with ZipFile(package) as bundle:
    names = set(bundle.namelist())
    required = {'python.wasm', 'licenses/CPython-LICENSE', 'licenses/CHANGES', 'licenses/wazero-LICENSE', 'licenses/wazero-NOTICE'}
    for module in sorted(python.PRECOMPILE):
      name: str = f'lib/python3.14/{module}.pyc'
      required.add(name)
      data: bytes = bundle.read(name)
      if name[:-1] in names or len(data) <= 16 or data[2:16] != b'\r\n' + bytes(12):
        raise ValueError(f'Invalid cached module {name}')
    if not required.issubset(names) or len(names) != len(bundle.infolist()) or bundle.testzip() is not None:
      raise ValueError('Missing, duplicated or corrupt Python assets')
    for name in names - required:
      if not name.startswith('lib/python3.14/') or not name.endswith('.py') or '..' in name.split('/'):
        raise ValueError('Unexpected Python asset')
      if name.split('/')[2].removesuffix('.py') not in python.LIBRARY:
        raise ValueError('Unexpected Python module')
    wasm = bundle.read('python.wasm')
    if python.executable(wasm) != wasm or hashlib.sha256(wasm).hexdigest() != WASM_DIGEST:
      raise ValueError('Unexpected CPython module')
  with tempfile.TemporaryDirectory(dir=root.parent) as work:
    trial = Path(work)
    invalid = trial / 'corrupt.zip'
    invalid.write_bytes(bytes(14414668))
    try:
      python.verify(invalid)
    except ValueError:
      pass
    else:
      raise ValueError('Invalid source archive accepted')
    (trial / 'go.mod').write_text('module offline\n')
    (trial / 'go.sum').touch()
    (trial / 'internal/plugin').mkdir(parents=True)
    python.require(trial, True)
    (trial / 'internal/plugin/mobile_python_assets.go').touch()
    (trial / 'internal/plugin/mobile_python.zip').touch()
    os.environ['MAGPIE_PYTHON_ARCHIVE'] = str(invalid)
    os.environ['MAGPIE_IOS_PYTHON'] = '0'
    python.apply(trial)
    python.apply(trial)
    verify(trial)
  print(f'CPython {python.VERSION} WASI, {len(wasm)} bytes, {package.stat().st_size} bytes bundled, {len(names)} entries')


if __name__ == '__main__':
  verify(Path(sys.argv[1] if len(sys.argv) > 1 else 'build/core/source').resolve())
