from __future__ import annotations

import hashlib
import json
import os
import subprocess
import tempfile
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo

VERSION = '3.14.11'
ARCHIVE = f'python-{VERSION}-wasi_sdk-24.zip'
URL = f'https://github.com/brettcannon/cpython-wasi-build/releases/download/v{VERSION}/{ARCHIVE}'
DIGEST = 'b14b2a33a64ab8b48cc21ab0fcc87d6164de8b60edb174d75a031ccea5112a81'
MODULE = 'github.com/tetratelabs/wazero'
RELEASE = 'v1.12.0'
SUM = 'h1:DuWcpNu/FzgEXgGBDp8J1Spc+CWOvvtvVyjKlaZopYU='
MOD_SUM = 'h1:LvKtzl2RqO4gyF27BiXU+nKAjcV8f38U+kP/q2vgxh0='
LIBRARY = frozenset('''
__future__ _collections_abc _colorize _opcode_metadata _py_abc _py_warnings
_pydatetime _pydecimal _pylong _strptime _weakrefset abc annotationlib ast
base64 bisect calendar codecs collections colorsys contextlib copy copyreg
csv dataclasses datetime decimal difflib dis encodings enum fnmatch fractions
functools genericpath heapq io json keyword linecache numbers opcode operator
os posixpath pprint random re reprlib stat statistics string struct textwrap
token tokenize traceback types typing warnings weakref
'''.split())


def verify(path: Path) -> None:
  if path.stat().st_size != 14414668 or hashlib.sha256(path.read_bytes()).hexdigest() != DIGEST:
    raise ValueError('CPython WASI release checksum mismatch')


def archive(cache: Path) -> Path:
  local = os.environ.get('MAGPIE_PYTHON_ARCHIVE')
  path = Path(local) if local else cache / ARCHIVE
  if not local and not path.exists():
    cache.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=cache) as directory:
      download = Path(directory) / ARCHIVE
      subprocess.run(['curl', '--proto', '=https', '--proto-redir', '=https', '--fail', '--silent', '--show-error', '--location', '--retry', '3', '--max-time', '180', '--max-filesize', '14414668', '--output', str(download), URL], check=True)
      verify(download)
      download.replace(path)
  verify(path)
  return path


def executable(data: bytes) -> bytes:
  if data[:8] != b'\0asm\x01\0\0\0':
    raise ValueError('Expected WASM version 1')
  result = bytearray(data[:8])
  pos = 8
  while pos < len(data):
    start = pos
    pos += 1
    size = 0
    for shift in range(0, 35, 7):
      part = data[pos]
      pos += 1
      size |= (part & 127) << shift
      if part < 128:
        break
    else:
      raise ValueError('Invalid WASM section size')
    pos += size
    if pos > len(data):
      raise ValueError('Truncated WASM section')
    if data[start] != 0:
      result.extend(data[start:pos])
  return bytes(result)


def require(root: Path, enabled: bool) -> None:
  for name, lines in [('go.mod', [f'require {MODULE} {RELEASE}']), ('go.sum', [f'{MODULE} {RELEASE} {SUM}', f'{MODULE} {RELEASE}/go.mod {MOD_SUM}'])]:
    path = root / name
    text = path.read_text()
    found = {line.strip().removeprefix('require ') for line in text.splitlines() if MODULE in line}
    expected = {line.removeprefix('require ') for line in lines}
    if found and found != expected:
      raise ValueError(f'Unexpected wazero dependency in {name}')
    if enabled and not found:
      path.write_text(text.rstrip() + '\n\n' + '\n'.join(lines) + '\n')
    if not enabled and found:
      path.write_text('\n'.join(line for line in text.splitlines() if MODULE not in line).rstrip() + '\n')


def notices(root: Path) -> Path:
  info = json.loads(subprocess.check_output([os.environ.get('GO_BINARY', 'go'), 'mod', 'download', '-json', f'{MODULE}@{RELEASE}'], cwd=root))
  if info['Sum'] != SUM or info['GoModSum'] != MOD_SUM:
    raise ValueError('wazero module checksum mismatch')
  return Path(info['Dir'])


PRECOMPILE = frozenset('''
encodings/__init__ encodings/aliases encodings/utf_8 encodings/ascii encodings/latin_1
json/__init__ json/decoder json/encoder json/scanner re/__init__ re/_compiler
re/_constants re/_parser re/_casefix enum copyreg functools types operator keyword
reprlib collections/__init__ _collections_abc _weakrefset
'''.split())


def bytecode(root: Path, release: ZipFile, wasm: bytes) -> dict[str, bytes]:
  tool: Path = Path(__file__).resolve().parent / 'tools/pythoncache/main.go'
  inputs: list[str] = [f'lib/python3.14/{name}.py' for name in sorted(PRECOMPILE)]
  with tempfile.TemporaryDirectory(dir=root.parent) as directory:
    stage: Path = Path(directory).resolve()
    (stage / 'python.wasm').write_bytes(wasm)
    for name in sorted(release.namelist()):
      if not name.startswith('lib/python3.14/') or not name.endswith('.py') or name.split('/')[2].removesuffix('.py') not in LIBRARY or '..' in name.split('/'):
        continue
      dest: Path = stage / name
      dest.parent.mkdir(parents=True, exist_ok=True)
      dest.write_bytes(release.read(name))
    env: dict[str, str] = {k: v for k, v in os.environ.items() if k not in ('GOOS', 'GOARCH', 'GOFLAGS', 'GOARM64')}
    env['CGO_ENABLED'] = '0'
    subprocess.run([env.get('GO_BINARY', 'go'), 'run', '-mod=readonly', str(tool), str(stage), *['/' + name for name in inputs]], cwd=root, check=True, env=env)
    return {name: (stage / (name + 'c')).read_bytes() for name in inputs}


def pack(source: Path, licenses: Path, target: Path) -> None:
  verify(source)
  with ZipFile(source) as release, ZipFile(target, 'w') as bundle:
    def include(name: str, data: bytes) -> None:
      bundle.writestr(ZipInfo(name), data, compress_type=ZIP_DEFLATED, compresslevel=9)

    wasm: bytes = executable(release.read('python.wasm'))
    cache: dict[str, bytes] = bytecode(target.parents[2], release, wasm)
    include('python.wasm', wasm)
    include('licenses/CPython-LICENSE', release.read('LICENSE'))
    include('licenses/CHANGES', f'CPython {VERSION} for WASI. Custom WebAssembly sections removed. Selected standard library modules, including bytecode compiled by this WASI interpreter.\n'.encode())
    for name in ('LICENSE', 'NOTICE'):
      include(f'licenses/wazero-{name}', (licenses / name).read_bytes())
    prefix = 'lib/python3.14/'
    for name in sorted(release.namelist()):
      if name.startswith(prefix) and name.endswith('.py') and name[len(prefix):].split('/')[0].removesuffix('.py') in LIBRARY:
        if name in cache:
          include(name + 'c', cache[name])
        else:
          include(name, release.read(name))


def apply(root: Path) -> None:
  enabled = os.environ.get('MAGPIE_IOS_PYTHON') == '1'
  require(root, enabled)
  plugin = root / 'internal/plugin'
  binding = plugin / 'mobile_python_assets.go'
  bundle = plugin / 'mobile_python.zip'
  disabled = plugin / 'ios_python_disabled.go'
  if not enabled:
    for file in plugin.glob('mobile_python*.go'):
      file.unlink()
    bundle.unlink(missing_ok=True)
    disabled.write_text('''package plugin

import "errors"

func (vm *mobileVM) runPython(raw, input string) (string, error) {
  return "", errors.New("标准版不支持本地 Python，请使用包含离线 Python 的版本")
}
''')
    return
  source = archive(root.parent / 'python-cache')
  pack(source, notices(root), bundle)
  disabled.unlink(missing_ok=True)
  for file in (Path(__file__).parent / 'overlay').glob('mobile_python*.go'):
    (plugin / file.name).write_bytes(file.read_bytes())
  binding.write_text('package plugin\n\nimport _ "embed"\n\n//go:embed mobile_python.zip\nvar iosPythonArchive string\n')
