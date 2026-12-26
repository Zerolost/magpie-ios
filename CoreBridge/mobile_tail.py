from pathlib import Path
import json
import os
import shutil
import subprocess

VERSION: str = 'v1.102.5'
MODULE: str = 'tailscale.com'
CHECKSUM: str = 'h1:2jK9VxQU4Vq/tyR7f2U2NqINxU0pV7R14TDBFsfguHE='
MANIFEST: str = 'h1:47bv91Xbg4K1p5wti7F1dmKvUVWV5BXF78d9EWJ+d6c='


def apply(root: Path) -> None:
  go: str = os.environ.get('GO_BINARY', 'go')
  def run(*args: str, ios: bool = False) -> str:
    env: dict[str,str] = dict(os.environ)
    if ios:
      env.update(GOOS='ios', GOARCH='arm64', CGO_ENABLED='1')
    return subprocess.check_output([go,*args],cwd=root,text=True,env=env)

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
  pkg: dict[str,str] = json.loads(run('mod','download','-json',f'{MODULE}@{VERSION}'))
  if pkg.get('Sum')!=CHECKSUM or pkg.get('GoModSum')!=MANIFEST:
    raise ValueError('Unexpected Tailscale module checksum')
  src: Path = Path(pkg['Dir'])
  target: Path = root.parent / ('tsnet-'+VERSION)
  if not target.is_dir():
    shutil.copytree(src,target,copy_function=shutil.copyfile)
  script: Path = Path('tsnet/tsnet.go')
  ts: str = (src / script).read_text()
  anchor: str = 'func (s *Server) startLogger(closePool *closeOnErrorPool, health *health.Tracker, tsLogf logger.Logf) error {\n\tif testenv.InTest() {'
  if ts.count(anchor)!=1:
    raise ValueError('Unexpected tsnet log policy')
  ts = ts.replace(anchor,anchor.replace('if testenv.InTest()', 'if s.Dir != "" || testenv.InTest()'))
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
  (target / script).write_text(ts)
  run('mod','edit',f'-require={MODULE}@{VERSION}',f'-replace={MODULE}=../{target.name}')
  run('list','-mod=mod','-deps','-test','-tags=nogui','./cmd/magpieios')
  run('list','-mod=mod','-deps','-tags=nogui','./cmd/magpieios',ios=True)
