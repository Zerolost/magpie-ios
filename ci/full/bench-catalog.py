from __future__ import annotations

import json
import os
import statistics
import subprocess
import tempfile
from pathlib import Path
from typing import Any

base: str = '5b37cfe292b230df0303e008bf7016519becfc4f'
root: Path = Path.cwd()
source: Path = root / 'build/core/source'
output: Path = root / 'build/full/tests'
assert os.environ.get('GITHUB_ACTIONS') == 'true'
old: str = subprocess.check_output(['git','show',base+':CoreBridge/overlay/mobile_catalog.go'],text=True)
start: int = old.index('func readIOSRegistry(')
lookup: str = old[start:old.index('\n}',start)+2].replace('func readIOSRegistry(', 'func previousRegistry(')
install: str = subprocess.check_output(['git','show',base+':CoreBridge/overlay/mobile_install.go'],text=True)
for source_text, marker, before_name, after_name in [
  (old, 'func (m iosNPMRegistryMap) resolve(', 'resolve(', 'previousResolve('),
  (install, 'func iosPackageRootName(', 'iosPackageRootName(', 'previousRootName('),
  (install, 'func iosPackageManifestName(', 'iosPackageManifestName(', 'previousManifest(')
]:
  first: int = source_text.index(marker)
  lookup += '\n' + source_text[first:source_text.index('\n}', first)+2].replace(before_name, after_name)
lookup = lookup.replace('iosPackageRootName(', 'previousRootName(').replace('iosPackageManifestName(', 'previousManifest(')
harness: str = Path('ci/full/bench-mobile.go').read_text()
pair: str = harness[harness.index('func mobilePair'):harness.index('func TestMobileListParity')]
code: str = '''package plugin
import (
  "encoding/json"
  "errors"
  "os"
  "path/filepath"
  "strings"
  "github.com/yetone/magpie/internal/settings"
  "fmt"
  "reflect"
  "runtime"
  "testing"
  "time"
)
''' + lookup + '\n' + pair + '''
func TestCatalogComparison(t *testing.T) {
  for _,n:=range []int{1,16,128,512,1024} {
    t.Run(fmt.Sprint(n),func(t *testing.T){
      entries:=iosCatalogFixture(t,n)
      resolve:=func(read func()(iosNPMRegistryMap,error), target func(iosNPMRegistryMap,string)(string,string))map[string]string {
        registry,err:=read()
        if err!=nil {t.Fatal(err)}
        roots:=make(map[string]string,n)
        for _,e:=range entries {
          root,_:=target(registry,e.Spec)
          if root=="" {t.Fatal("incomplete result")}
          roots[e.Spec]=root
        }
        if len(roots)!=n {t.Fatal("unexpected size")}
        return roots
      }
      before:=func()map[string]string{return resolve(previousRegistry,iosNPMRegistryMap.previousResolve)}
      after:=func()map[string]string{return resolve(readIOSRegistry,iosNPMRegistryMap.resolve)}
      mobilePair(t,fmt.Sprintf("npm-targets-%d",n),1,before,after)
    })
  }
}
'''
with tempfile.TemporaryDirectory() as tmp:
  case: Path = Path(tmp).resolve() / 'catalog_test.go'
  case.write_text(code)
  config: Path = case.with_suffix('.json')
  config.write_text(json.dumps({'Replace':{str(source/'internal/plugin/mobile_comparison_test.go'):str(case)}}))
  proc: subprocess.CompletedProcess = subprocess.run(['go','test','-count=1','-timeout=6m','-tags=nogui',f'-overlay={config}','-v','-run','^TestCatalogComparison$','./internal/plugin'],cwd=source,text=True,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
  print(proc.stdout)
  proc.check_returncode()
rows: dict[str,list[list[int]]] = {}
for line in proc.stdout.splitlines():
  if 'mobile-sample ' not in line:
    continue
  name,*cols=line.split('mobile-sample ',1)[1].split()
  rows.setdefault(name,[]).append(list(map(int,cols)))
assert len(rows)==5
summary: dict[str,Any] = {'base':base,'head':os.environ['GITHUB_SHA'],'scope':'npm target resolution for pages and panels, warm registry read and resolution in 2.0.15 vs candidate with identical filesystem checks, same fixture and manifests, AB/BA with parity, excludes rendering and HTTP','cases':{},'samples':rows}
for name,items in rows.items():
  assert [x[0] for x in items]==list(range(12))
  old_ms,new_ms = [statistics.median(x[i]/1e6 for x in items) for i in (2,3)]
  summary['cases'][name]={'old_ms':old_ms,'new_ms':new_ms,'speedup':old_ms/new_ms,'old_alloc_bytes':statistics.median(x[4] for x in items),'new_alloc_bytes':statistics.median(x[5] for x in items)}
print(summary['cases'])
(output/'bench-catalog.json').write_text(json.dumps(summary,indent=2)+'\n')
