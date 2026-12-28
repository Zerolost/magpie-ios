from __future__ import annotations

import gzip
import hashlib
import json
import os
import re
import subprocess
import zipfile
from pathlib import Path

ASSET_LIMIT: int = 8 << 20
SNAPSHOT_LIMIT: int = 1 << 20
LANGUAGES: tuple[str, ...] = ('zh', 'zh-TW', 'ja', 'de', 'ko')
BLOCK: re.Pattern[bytes] = re.compile(rb'^  "?([\w-]+)"?: \{[^\n]*\n.*?^  },?\r?(?:\n|\Z)', re.M | re.S)


def patch(path: Path, old: str, new: str) -> None:
  source: str = path.read_text()
  if source.count(old) != 1:
    raise ValueError(f'Unexpected asset reader in {path}')
  path.write_text(source.replace(old, new, 1))


def language_hashes(gui: Path) -> None:
  assets: Path = gui / 'assets'
  rows: list[str] = ['package gui', '', 'var iosSizeWords = map[string]string{']
  root: Path = gui.parent.parent
  tool: Path = root / 'build/iosassetverify/main.go'
  tool.parent.mkdir(parents=True, exist_ok=True)
  tool.write_bytes(Path(__file__).with_name('tools').joinpath('assetverify/main.go').read_bytes())
  hashes: dict[str, str] = json.loads(subprocess.check_output([os.environ.get('GO_BINARY', 'go'), 'run', '-mod=readonly', '-buildvcs=false', './build/iosassetverify'], cwd=root))
  path: Path
  for path in sorted(assets.rglob('i18n.js')):
    src: bytes = path.read_bytes()
    blocks: list[re.Match[bytes]] = list(BLOCK.finditer(src))
    if sorted(m[1].decode() for m in blocks) != sorted(LANGUAGES):
      raise ValueError(f'Unexpected language blocks in {path}')
    lang: str
    for lang in ('en', *LANGUAGES):
      key: str = path.relative_to(assets).as_posix() + ':' + lang
      digest: str = hashes[key]
      if not re.fullmatch('[a-f0-9]{12}', digest):
        raise ValueError(f'Invalid language digest for {key}')
      rows.append(f'  {json.dumps(key)}: "{digest}",')
  (gui / 'ios_size_words.go').write_text('\n'.join([*rows, '}', '']))
  anchor: str = 'b, ok := wordsOf(name, lang)\n\t\tif !ok {'
  patch(gui / 'onelang.go', anchor, '''if hash, found := iosSizeWords[name+":"+lang]; staticFixed && found {
      return []byte(`src="` + name + "?v=" + hash + "&l=" + lang + `"`)
    }
    ''' + anchor)


def configure(root: Path) -> None:
  source: Path = root / 'internal'
  package: str
  for package in ('gui/assets', 'library/snapshots', 'codexcat/bundled'):
    patch(source / (package + '_embed.go'), '//go:build !packedassets\n', '//go:build !packedassets && !nogui\n')
    suffix: str
    for suffix in ('_packed.go', '_packed_test.go'):
      patch(source / (package + suffix), '//go:build packedassets\n', '//go:build packedassets || nogui\n')
    if package != 'gui/assets':
      patch(source / (package + '_packed.go'), 'b, err := io.ReadAll(zr)', f'''defer zr.Close()
  b, err := io.ReadAll(io.LimitReader(zr, {SNAPSHOT_LIMIT + 1}))
  if len(b) > {SNAPSHOT_LIMIT} {{
    panic("oversized embedded snapshot")
  }}''')
  decoder: Path = source / 'zipzstd/zipzstd.go'
  patch(decoder, 'd, _ := decoders.Get().(*zstd.Decoder)', f'''if size > {ASSET_LIMIT} {{
    return nil, zip.ErrFormat
  }}
  d, _ := decoders.Get().(*zstd.Decoder)''')
  patch(decoder, 'zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true))',
        f'zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true), zstd.WithDecoderMaxMemory({ASSET_LIMIT}), zstd.WithDecodeAllCapLimit(true))')
  language_hashes(source / 'gui')
  regression: Path = Path(__file__).with_name('mobile_size_test.go.in')
  (source / 'gui/ios_size_assets_test.go').write_bytes(regression.read_bytes())


def verify(gui: Path) -> None:
  packed: Path = gui / 'assets.zip'
  files: dict[str, Path] = {p.relative_to(gui).as_posix(): p for p in (gui / 'assets').rglob('*')
                            if p.is_file() and not any(part.startswith(('.', '_')) for part in p.relative_to(gui).parts)}
  with zipfile.ZipFile(packed) as archive:
    if archive.namelist() != sorted(files):
      raise ValueError('Packed GUI filenames do not match embedded assets')
    entry: zipfile.ZipInfo
    for entry in archive.infolist():
      path: Path = files[entry.filename]
      if entry.file_size > ASSET_LIMIT or len(entry.comment) != 32:
        raise ValueError(f'Unexpected packed metadata for {path}')
      if path.suffix in ('.js', '.css', '.svg', '.html', '.json') and entry.compress_type != 93:
        raise ValueError(f'Expected Zstandard for {path}')
      if path.suffix not in ('.js', '.css') or path.name == 'i18n.js' or entry.filename.startswith('assets/vendor/'):
        if entry.comment != hashlib.sha256(path.read_bytes()).digest():
          raise ValueError(f'Packed content changed for {path}')
  original: int = sum(p.stat().st_size for p in files.values())
  if packed.stat().st_size >= original:
    raise ValueError('Packed GUI did not shrink')
  print(f'Embedded GUI {len(files)} files, {original} -> {packed.stat().st_size} bytes')


def apply(root: Path) -> None:
  run: list[str] = [os.environ.get('GO_BINARY', 'go'), 'run', '-mod=readonly', '-buildvcs=false']
  subprocess.run([*run, './build/assetpack', 'internal/gui/assets', 'internal/gui/assets.zip'], cwd=root, check=True)
  verify(root / 'internal/gui')
  subprocess.run([*run, './build/datapack'], cwd=root, check=True)
  name: str
  for name in ('library/market_servers', 'library/market_skills', 'library/market_claude', 'library/market_pi', 'codexcat/codex_instructions'):
    path: Path = root / 'internal' / (name + '.json')
    with gzip.open(path.with_suffix('.json.gz'), 'rb') as packed:
      if path.stat().st_size > SNAPSHOT_LIMIT or packed.read(SNAPSHOT_LIMIT + 1) != path.read_bytes():
        raise ValueError(f'Invalid packed data for {path}')
  configure(root)
