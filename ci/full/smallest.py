from pathlib import Path
from zipfile import ZipFile
from hashlib import sha256
import os
import sys


def digest(stream) -> bytes:
  result = sha256()
  for chunk in iter(lambda: stream.read(1024 * 1024), b''):
    result.update(chunk)
  return result.digest()


def verify(root: Path, candidates: list[Path]) -> Path:
  expected: dict[str, tuple[bytes, int]] = {}
  for item in root.rglob('*'):
    if item.is_symlink():
      raise ValueError('Symlink not supported')
    if item.is_file():
      with item.open('rb') as source:
        expected[item.relative_to(root.parent).as_posix()] = digest(source), item.stat().st_mode & 0o111
  if not expected:
    raise ValueError('Empty payload')
  for candidate in candidates:
    with ZipFile(candidate) as archive:
      seen: set[str] = set()
      for entry in archive.infolist():
        name: str = entry.filename
        if name in seen or not name.startswith('Payload/') or '..' in name.split('/') or entry.compress_type not in (0, 8):
          raise ValueError('Unexpected IPA entry')
        seen.add(name)
        if entry.is_dir():
          continue
        with archive.open(entry) as stream:
          if expected.get(name) != (digest(stream), (entry.external_attr >> 16) & 0o111):
            raise ValueError('Payload bytes or executable flags differ for ' + name)
      if expected.keys() - seen:
        raise ValueError('Missing payload files')
  return min(candidates, key=lambda file: file.stat().st_size)


if __name__ == '__main__':
  files: list[Path] = list(map(Path, sys.argv[2:]))
  winner: Path = verify(Path(sys.argv[1]), files)
  print('Verified IPA sizes', [item.stat().st_size for item in files], 'selected', winner.stat().st_size)
  if winner != files[0]:
    os.replace(winner, files[0])
