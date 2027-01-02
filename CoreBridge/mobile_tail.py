import base64
import hashlib
import json
import os
import re
import shutil
import subprocess
from pathlib import Path
from typing import NamedTuple

MODULE: str = 'tailscale.com'


class Pin(NamedTuple):
  version: str
  minimum: tuple[int, int, int]
  checksum: str
  manifest: str
  log_guard: str


PINS: tuple[Pin, ...] = (
  Pin('v1.106.7', (1, 27, 4), 'h1:UFEwT20+pFrRzvfAaotA3GboGB36bYE156nZYHG41iI=',
      'h1:08g+sbSF/Fp0Ax7W+vbaiuGBdoy9U8V+9v3ipvgUodU=', '!buildfeatures.HasLogTail || testenv.InTest()'),
  Pin('v1.102.5', (1, 26, 6), 'h1:2jK9VxQU4Vq/tyR7f2U2NqINxU0pV7R14TDBFsfguHE=',
      'h1:47bv91Xbg4K1p5wti7F1dmKvUVWV5BXF78d9EWJ+d6c=', 'testenv.InTest()'),
)


def compatible(go_version: str) -> Pin:
  match: re.Match[str] | None = re.fullmatch(r'go(\d+)\.(\d+)\.(\d+)', go_version)
  if match:
    for pin in PINS:
      if tuple(map(int, match.groups())) >= pin.minimum:
        return pin
  raise ValueError('Unsupported Go toolchain for Tailscale')


def verify_tree(root: Path, pin: Pin, script: Path, original: bytes) -> None:
  digest = hashlib.sha256()
  for name in sorted(path.relative_to(root).as_posix() for path in root.rglob('*')):
    path: Path = root / name
    if path.is_symlink() or '\n' in name:
      raise ValueError('Unexpected tsnet output path')
    if path.is_dir():
      continue
    content: bytes = original if path == root / script else path.read_bytes()
    checksum: str = hashlib.sha256(content).hexdigest()
    digest.update(f'{checksum}  {MODULE}@{pin.version}/{name}\n'.encode())
  if 'h1:' + base64.b64encode(digest.digest()).decode() != pin.checksum:
    raise ValueError('Unexpected Tailscale source checksum')


def apply(root: Path) -> None:
  go: str = os.environ.get('GO_BINARY', 'go')
  def run(*args: str, ios: bool = False) -> str:
    env: dict[str,str] = dict(os.environ)
    if ios:
      env.update(GOOS='ios', GOARCH='arm64', CGO_ENABLED='1')
    return subprocess.check_output([go,*args],cwd=root,text=True,env=env)

  pin: Pin = compatible(run('env', 'GOVERSION').strip())
  pkg: dict[str, str] = json.loads(run('mod', 'download', '-json', f'{MODULE}@{pin.version}'))
  if (pkg.get('Path'), pkg.get('Version'), pkg.get('Sum'), pkg.get('GoModSum')) != (MODULE, pin.version, pin.checksum, pin.manifest):
    raise ValueError('Unexpected Tailscale module checksum')
  overlay: Path = Path(__file__).parent / 'overlay'
  dst: Path = root / 'cmd/magpieios'
  for source in overlay.glob('tail*.go'):
    folder: Path = root / 'internal/netproxy' if source.name.startswith('tailroute') else dst
    text: str = source.read_text()
    if source.name=='tailnode.go':
      text = text.replace('func MagpieTailCommand(', '//export MagpieTailCommand\nfunc MagpieTailCommand(')
    (folder / source.name).write_text(text)
  proxy: Path = root / 'internal/netproxy/netproxy.go'
  data: str = proxy.read_text()
  for old,new in [
    ('type route struct {', 'type route struct {\n\ttail *IOSTailRoute'),
    ('r := route{owner: iosRequestPool(req),','r := route{tail: iosTailChoice(req,choice), owner: iosRequestPool(req),'),
    ('if pool, ok := calmed.Load(d.base); ok {','if r.tail!=nil {r.tail.install(t)}\n\tif pool, ok := calmed.Load(d.base); ok {')
  ]:
    if data.count(old)!=1:
      raise RuntimeError(f'Tail route anchor changed: {old}')
    data = data.replace(old,new)
  proxy.write_text(data)
  src: Path = Path(pkg['Dir'])
  target: Path = root.parent / ('tsnet-' + pin.version)
  script: Path = Path('tsnet/tsnet.go')
  original: bytes = (src / script).read_bytes()
  ts: str = original.decode()
  anchor: str = 'func (s *Server) startLogger(closePool *closeOnErrorPool, health *health.Tracker, tsLogf logger.Logf) error {\n\tif ' + pin.log_guard + ' {\n\t\treturn nil\n\t}'
  if ts.count(anchor) != 1:
    raise ValueError('Unexpected tsnet log policy')
  ts = ts.replace(anchor, anchor.replace('if ', 'if s.Dir != "" || '))
  ts += f'\nconst MagpieVersion = "{pin.version[1:]}"\n'
  ts += '''
func (s *Server) MagpieDial(ctx context.Context, network, address string) (net.Conn,error) {
  if network!="tcp" && network!="tcp4" && network!="tcp6" {return nil,errors.New("unsupported private transport")}
  if err:=s.awaitRunning(ctx);err!=nil{return nil,err}
  dst,ok,err:=s.dialer.UserDialPlan(ctx,network,address)
  if err!=nil{return nil,err}
  if !ok || !dst.Addr().IsGlobalUnicast() || dst.Addr().IsLoopback() || dst.Addr().Unmap().String()=="169.254.169.254" {return nil,errors.New("no Tailscale route")}
  return s.dialer.NetstackDialTCP(ctx,dst)
}
'''
  if target.is_symlink():
    raise ValueError('Unexpected tsnet output path')
  if not target.is_dir():
    shutil.copytree(src, target, copy_function=shutil.copyfile, symlinks=True)
  verify_tree(target, pin, script, original)
  (target / script).write_text(ts)
  run('mod', 'edit', f'-require={MODULE}@{pin.version}', f'-replace={MODULE}=../{target.name}')
  run('list','-mod=mod','-deps','-test','-tags=nogui','./cmd/magpieios')
  run('list','-mod=mod','-deps','-tags=nogui','./cmd/magpieios',ios=True)


def check_update() -> None:
  from urllib.request import urlopen
  with urlopen('https://api.github.com/repos/tailscale/tailscale/releases/latest', timeout=12) as response:
    release: dict[str, object] = json.load(response)
  version: object = release.get('tag_name')
  if release.get('draft') is not False or release.get('prerelease') is not False or not isinstance(version, str) or not re.fullmatch(r'v\d+\.\d+\.\d+', version):
    raise ValueError('Unexpected Tailscale release metadata')
  print('GitHub 最新正式发布', version)
  for pin in PINS:
    print('已锁定', pin.version, '最低 Go 版本', '.'.join(map(str, pin.minimum)))
  if version not in {pin.version for pin in PINS}:
    print('该版本未锁定，需先核验 Go 校验和、工具链兼容性并测试。')


if __name__ == '__main__':
  import argparse
  parser: argparse.ArgumentParser = argparse.ArgumentParser()
  parser.add_argument('--check', required=True, action='store_true')
  parser.parse_args()
  check_update()
