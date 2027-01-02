from pathlib import Path


def apply(root: Path) -> None:
  overlay: Path = Path(__file__).parent / 'overlay'
  plugins: Path = root / 'internal/plugin'
  gui: Path = root / 'internal/gui'

  def edit(path: Path, old: str, new: str, end: str = '') -> None:
    text: str = path.read_text()
    if text.count(old) != 1:
      raise RuntimeError(f'{path} mismatch: {old[:80]}')
    if end:
      start: int = text.index(old)
      old = text[start:text.index(end, start + len(old))]
    path.write_text(text.replace(old, new))

  with (root / 'go.mod').open('a') as file:
    file.write('\nrequire github.com/evanw/esbuild v0.25.5\n')
  with (root / 'go.sum').open('a') as file:
    file.write('\ngithub.com/evanw/esbuild v0.25.5 h1:E+JpeY5S/1LFmnX1vtuZqUKT7qDVcfXdhzMhM3uIKFs=\ngithub.com/evanw/esbuild v0.25.5/go.mod h1:D2vIQZqV/vIf/VRHtViaUtViZmG7o+kKmlBfVQuRi48=\n')
  with (root / 'go.mod').open('a') as file:
    file.write('require github.com/andybalholm/brotli v1.1.1\n')
  with (root / 'go.sum').open('a') as file:
    file.write('github.com/andybalholm/brotli v1.1.1 h1:PR2pgnyFznKEugtsUo0xLdDop5SKXd5Qf5ysW+7XdTA=\ngithub.com/andybalholm/brotli v1.1.1/go.mod h1:05ib4cKhjx3OQYUY22hTVd34Bc8upXjOLL2rKwwZBoA=\n')
  with (root / 'go.mod').open('a') as file:
    file.write('require github.com/Ikaleio/dubias/sdk/go v0.4.0\n')
  with (root / 'go.sum').open('a') as file:
    file.write('github.com/Ikaleio/dubias/sdk/go v0.4.0 h1:6fjwLxqwMlUX7Oc36adx+Dnr//AhwROOmHhKq6ign14=\ngithub.com/Ikaleio/dubias/sdk/go v0.4.0/go.mod h1:m0DEuPKAdepmQgFDtigkPYooBVZv/smNX+WZpp9Ekg8=\n')
  for file in overlay.glob('mobile_*.go'):
    if file.name in {'mobile_host.go','mobile_library.go','mobile_login.go','mobile_node_zip_test.go'}:
      continue
    destination: Path = gui if '_gui' in file.name else plugins
    (destination / file.name).write_bytes(file.read_bytes())
  (plugins / 'mobile_host.go').write_bytes((overlay / 'mobile_host.go').read_bytes())
  from mobile_friends import apply as wire_friends
  from mobile_python import apply as wire_python
  wire_python(root)
  runtime: str = (overlay / 'bun_compat.js').read_text()
  modules: str = '\n'.join((overlay / name).read_text() for name in ['mobile_tls.js', 'mobile_http_service.js'])
  (plugins / 'bun_compat.js').write_text(runtime.replace('const require = (() => {', modules + '\nconst require = (() => {'))
  from mobile_usage import apply as wire_usage
  wire_usage(root, edit)
  edit(plugins / 'mobile_provider.go', 'if _, only := Middleware(spec); only {', 'if w, only := Window(spec); w != nil && (only || w.Page != nil && w.Page.Service != nil && !IOSHostedModule(spec)) { return "", false }\n\tif _, only := Middleware(spec); only {')
  pages = gui / 'pluginpage.go'
  edit(pages, 'if strings.HasPrefix(rel, pageServicePath) {', 'if page != nil && page.service != nil && mobilePageService(rw, r, page, rel) { return }\n\tif strings.HasPrefix(rel, pageServicePath) {')
  edit(pages, 'if hosted && rel == entry {', 'if hosted && rel == entry && !mobilePageInstalled(dir) {')
  edit(pages, 'if web && out[i].servicePort() > 0 {', 'if (web || mobilePageInstalled(out[i].dir)) && out[i].servicePort() > 0 {')
  edit(plugins / 'providers.go', 'ctx.Err() == nil && (Running() || HasBun())', 'ctx.Err() == nil && (HasMobileBundle() || Running() || HasBun())')
  edit(plugins / 'providers.go', 'func CancelAuthorization(session string) {', 'func CancelAuthorization(session string) {\n\tctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)\n\tdefer cancel()\n\t_ = mobileProviderCancel(ctx, session)', '\n}')
  edit(plugins / 'providers.go', 'func SetProviderOptions(ctx context.Context) error {\n\tif !Running() {', 'func SetProviderOptions(ctx context.Context) error {\n\tif !HasMobileBundle() && !Running() {')
  edit(plugins / 'providers.go', 'func SignOut(ctx context.Context, provider, account string) error {\n\tif Running() {', 'func SignOut(ctx context.Context, provider, account string) error {\n\tif HasMobileBundle() || Running() {')
  edit(root / 'internal/provider/plugin_relist.go', '!plugin.Running() && !plugin.HasBun()', '!plugin.HasMobileBundle() && !plugin.Running() && !plugin.HasBun()')
  for signature, cleanup in [('func EndHosts() {','iosWorkerState(true)'),('func RestartFor(specs ...string) {','iosStopWorkers(specs...)')]:
    edit(plugins / 'host.go', signature, signature + '\n\t' + cleanup)
  gateway: Path = plugins / 'gateway.go'
  edit(gateway, '\n\t"context"\n', '\n')
  edit(gateway, '\tfor _, e := range list().Plugins {\n\t\tif e.Off {\n\t\t\tcontinue\n\t\t}\n\t\tt := Target(e.Spec)', '''	catalog, _ := IOSActiveCatalog()
	for _, e := range catalog.Entries {
		t := catalog.Resolve(e.Spec)
		if t == "" {
			continue
		}''')
  edit(gateway, '// GatewayStates asks', '', '// HasGateway avoids')
  edit(gateway, 'type GatewayRun struct {', 'type GatewayRun struct {\n\tobservers []mobileObserver')
  edit(gateway, '// GatewayBegin bounds startup', '', '// SignInEvent is')
  source: str = gateway.read_text()
  gateway.write_text(source[:source.index('// GatewaySignIn hands')])
  edit(plugins / 'agent.go', 'if Gateway(target) != "" {', 'if mobileFile(target) { return true }\n\tif Gateway(target) != "" {')
  edit(plugins / 'host.go', 'func Plugins(ctx context.Context) ([]Loaded, error) {', 'func Plugins(ctx context.Context) ([]Loaded, error) {\n\treturn mobilePlugins(ctx)', '\n}')
  edit(plugins / 'store.go', 'func Target(spec string) string {\n\tif IsPath(spec) {\n\t\tp := strings.TrimPrefix(spec, "file://")\n\t\tif abs, err := filepath.Abs(p); err == nil {\n\t\t\treturn abs\n\t\t}\n\t\treturn p\n\t}\n\treturn filepath.Join(Dir(), "node_modules", filepath.FromSlash(Name(spec)))\n}', 'func Target(spec string) string {\n\tif IsPath(spec) {\n\t\tp := strings.TrimPrefix(spec, "file://")\n\t\tif abs, err := filepath.Abs(p); err == nil {\n\t\t\treturn abs\n\t\t}\n\t\treturn p\n\t}\n\tif target, ok := IOSPackageTarget(spec); ok { return target }\n\treturn filepath.Join(Dir(), "node_modules", filepath.FromSlash(Name(spec)))\n}')
  edit(plugins / 'store.go', '''func Name(spec string) string {
	if IsPath(spec) {
		return spec
	}
	if IsGit(spec) {
		spec = WithoutUser(spec)
''', '''func Name(spec string) string {
	if IsPath(spec) {
		return spec
	}
	if IsGit(spec) {
		if name := IOSGitPackageName(spec); name != "" { return name }
		spec = WithoutUser(spec)
''')
  signature: str = 'func install(ctx context.Context, spec string) error {'
  edit(plugins / 'store.go', signature, signature + '\n\tif os.Getenv("MAGPIE_IOS_GATEWAY") == "1" && !IsPath(spec) { return IOSInstallNPM(ctx, spec) }')
  edit(plugins / 'gitrev.go', 'func GitCommit(spec string) string {', 'func GitCommit(spec string) string {\n\tif commit := IOSGitPackageCommit(spec); commit != "" { return commit }')
  edit(plugins / 'store.go', 'func reinstall(ctx context.Context, spec string) error {', 'func reinstall(ctx context.Context, spec string) error {\n\tif os.Getenv("MAGPIE_IOS_GATEWAY") == "1" && IsGit(spec) { return IOSInstallNPM(ctx, spec) }')
  edit(plugins / 'store.go', '''\tif !IsPath(e.Spec) {
		// another entry of the same package (a folder's spec aside) still
		// needs it
		if bun, err := Bun(ctx); err == nil && !slices.ContainsFunc(l.Plugins, func(x Entry) bool { return !IsPath(x.Spec) && Name(x.Spec) == Name(e.Spec) }) {
			_ = removeDep(ctx, bun, Name(e.Spec))
		}
	}
''', '''\tif !IsPath(e.Spec) && !slices.ContainsFunc(l.Plugins, func(x Entry) bool { return !IsPath(x.Spec) && Name(x.Spec) == Name(e.Spec) }) {
		if _, mobile := IOSPackageTarget(e.Spec); mobile || os.Getenv("MAGPIE_IOS_GATEWAY")=="1" {
			if err := RemoveIOSPackage(e.Spec); err != nil {
            RestartFor(e.Spec)
				return err
			}
		} else if bun, err := Bun(ctx); err == nil {
			_ = removeDep(ctx, bun, Name(e.Spec))
		}
	}
''')
  edit(plugins / 'host.go', 'func callWithTimeout(ctx context.Context, method string, params, out any, timeout time.Duration) error {', 'func callWithTimeout(ctx context.Context, method string, params, out any, timeout time.Duration) error {\n\treturn mobileCallWithTimeout(ctx, method, params, out, timeout)', '\n}')
  edit(plugins / 'host.go', 'func Fetch(ctx context.Context, r FetchRequest) (*http.Response, error) {', 'func Fetch(ctx context.Context, r FetchRequest) (*http.Response, error) {\n\treturn mobileFetch(ctx, r)', '\n}')
  edit(plugins / 'tools.go', 'func RunTool(ctx context.Context, spec, name string, args json.RawMessage, agent string) (ToolAnswer, error) {', 'func RunTool(ctx context.Context, spec, name string, args json.RawMessage, agent string) (ToolAnswer, error) {\n\treturn mobileRunTool(ctx, spec, name, args, agent)', '\n}')
  for file, symbol in [('bun.go', 'Bun'), ('bunready.go', 'hostBun')]:
    sig: str = f'func {symbol}(ctx context.Context) (string, error) {{'
    edit(plugins / file, sig, sig + '\n\tif os.Getenv("MAGPIE_IOS_GATEWAY") == "1" { return "", fmt.Errorf("本机无法启动此插件需要的 Bun 进程，请切换到远程实例") }')
  mid: Path = root / 'internal/middleware/middleware.go'
  edit(mid, 'func compile(e plugin.Entry, file string) (*mw, error) {', '''func ValidateMobile(file string) error {
  _, err := compile(plugin.Entry{Spec:file}, file)
  return err
}

func compile(e plugin.Entry, file string) (*mw, error) {''')
  edit(mid, 'moejs.NewRuntime(moejs.Options{})', 'moejs.NewRuntime(moejs.Options{MemoryLimit:32 << 20, DisableDynamicCode:true})')
  edit(gui / 'plugins.go', 'if len(l.Plugins) > 0 && (plugin.Running() || plugin.HasBun()) {', 'if len(l.Plugins) > 0 {')
  edit(gui / 'plugins.go', 'func pluginRoutes(mux *http.ServeMux, w Windows) {', '''func pluginRoutes(mux *http.ServeMux, w Windows) {
  mux.HandleFunc("POST /api/plugins/try-tool", func(rw http.ResponseWriter, r *http.Request) {
    if !mobileLibraryLocal(rw, r) { return }
    var input struct { Spec, Name string; Args json.RawMessage }
    if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 64<<10)).Decode(&input); err != nil {
      fail(rw, errors.New("请输入 JSON 参数"))
      return
    }
    answer, err := plugin.RunTool(r.Context(), input.Spec, input.Name, input.Args, "Magpie iOS")
    if err != nil { fail(rw, err); return }
    writeJSON(rw, answer)
  })''')
  edit(gui / 'plugins.go', 'l := plugin.Load()', 'l,readErr:=plugin.LoadNow()\n  if readErr!=nil {s.Plugins=nil; s.Error=readErr.Error(); return s}')
  edit(gui / 'plugins.go', 'func pluginRoutes(mux *http.ServeMux, w Windows) {', 'func pluginRoutes(mux *http.ServeMux, w Windows) {\n  writeInstalled:=func(rw http.ResponseWriter,ctx context.Context){\n    state:=pluginsState(ctx,w)\n    if state.Plugins==nil {fail(rw,errors.New(state.Error));return}\n    writeJSON(rw,state)\n  }')
  pluginRoutes: Path = gui / 'plugins.go'
  installedCall: str = 'writeJSON(rw, pluginsState(ctx, w))'
  if pluginRoutes.read_text().count(installedCall)!=2:
    raise RuntimeError('Installed plugin routes changed')
  pluginRoutes.write_text(pluginRoutes.read_text().replace(installedCall, 'writeInstalled(rw,ctx)'))
  assets: Path = gui / 'assets'
  marker: str = 'document.getElementById("magpie-ios-native-shell")'
  annual: Path = assets / 'plugins/usage/annual'
  edit(annual / 'open.js', '  dialog.append(host);', f'''  dialog.append(host);
  if ({marker}) {{
    host.dataset.ios = "";
    dialog.style.cssText = "position:fixed;inset:0;margin:0;padding:0;border:0;width:100%;height:100%;max-width:none;max-height:none;overflow:hidden;overscroll-behavior:none";
  }}''')
  edit(annual / 'pages.js', '    ui.dataset.page = view.page;', '''    if (player.root.host.hasAttribute("data-ios") && ui.dataset.page !== view.page) {
      for (const id of ["#stage", "#copy", "#studio"]) $(id).scrollTop = 0;
    }
    ui.dataset.page = view.page;''')
  anchor: str = '@media(max-width:760px){.yearPicker{justify-content:center;margin-top:8px}}'
  edit(annual / 'player.css', anchor, anchor + '''
:host([data-ios]){display:block;height:100%}
:host([data-ios]) #review{overflow:auto;overscroll-behavior:contain;padding:env(safe-area-inset-top,0px) env(safe-area-inset-right,0px) max(env(safe-area-inset-bottom,0px),var(--magpie-tab-inset,0px)) env(safe-area-inset-left,0px)}
:host([data-ios]) .year-read{min-height:100%}
:host([data-ios]) #review :is(#toEntry,#prev,#next,#transport,.iconbtn,.year-read button,.yearPicker button,.mutebtn){min-width:44px;min-height:44px}
:host([data-ios]) .sheetHead h2{min-width:0;overflow-wrap:anywhere}
:host([data-ios]) .toolbox{margin-right:0}
:host([data-ios]) .sheetHead{position:sticky;top:0;background:var(--panel);z-index:2}
:host([data-ios]) .yearPicker{flex-wrap:wrap;justify-content:center}
:host([data-ios]) .choiceName{min-width:0;overflow:hidden;text-overflow:ellipsis}
:host([data-ios]) .choiceName b{display:inline}
:host([data-ios]) :is(.ranks,.startBtns,.tokenlist,.exports,.videoTools){flex-wrap:wrap}
@media(max-width:800px),(max-height:600px),(max-aspect-ratio:9/11){
  :host([data-ios]) #review #shell{--edge:clamp(12px,4vw,26px);height:100%;min-height:0;padding-block:0;grid-template:auto minmax(0,1fr) auto 50px/minmax(0,1fr)}
  :host([data-ios]) footer{grid-row:4}
  :host([data-ios]) :is(#stage,#studio){overflow:auto;overscroll-behavior:contain}
  :host([data-ios]) header{flex-wrap:wrap;padding-block:2px}
  :host([data-ios]) #trail{position:static;order:1;transform:none;width:100%;min-width:0}
  :host([data-ios]) .pip{height:24px;flex:1;padding:0}
  :host([data-ios]) .pip span{display:none}
  :host([data-ios]) #review #stage{display:grid;grid-template:minmax(148px,1fr) auto/minmax(0,1fr);justify-items:center;padding-block:5px;gap:6px}
  :host([data-ios]) #review #picture{grid-row:1;position:relative;inset:auto;transform:none;width:auto;height:100%;max-width:none;max-height:min(100%,90vw,460px);margin:0}
  :host([data-ios]) #art{position:absolute;inset:0}
  :host([data-ios]) #review #copy{width:100%;margin:0;text-align:center}
  :host([data-ios]) #studio{grid-template-rows:minmax(160px,1fr) auto;align-items:start}
  :host([data-ios]) #studio .editor button{min-height:36px}
  :host([data-ios]) #studio .options button{white-space:normal;min-width:0;overflow-wrap:anywhere}
  :host([data-ios]) .cell{min-height:44px;min-width:0}
  :host([data-ios]) .monthGrid button{min-height:36px}
  :host([data-ios]) .sourceList{gap:12px}
  :host([data-ios]) .sourceList span:first-child{padding-right:12px}
  :host([data-ios]) #manual{margin-left:10px}
}
@media(max-width:414px){
  :host([data-ios]) #profiles i{display:none}
  :host([data-ios]) #review #transport{padding:0}
  :host([data-ios]) #pageBtns{gap:4px}
  :host([data-ios]) :is(#profiles,#next,#language,#return){white-space:normal;line-height:1.2}
}
@media(max-height:600px) and (orientation:landscape){
  :host([data-ios]) #review #stage,:host([data-ios]) #review #studio{grid-template:minmax(0,1fr)/minmax(0,43%) minmax(0,1fr);gap:12px;padding-block:4px;width:100%}
  :host([data-ios]) #review #picture{grid-column:1;max-height:min(100%,38vw)}
  :host([data-ios]) #review #copy,:host([data-ios]) #studio .editor{grid-column:2;grid-row:1;max-height:100%;overflow:auto;overscroll-behavior:contain;align-self:center}
  :host([data-ios]) #review #trail{order:0;flex:1;margin-inline:12px}
  :host([data-ios]) .pip{height:44px}
  :host([data-ios]) .pip+.pip{margin-left:4px}
  :host([data-ios]) .pip:before{width:100%}
  :host([data-ios]) :is(.edition,.smallprint,#home span,.cell b){display:none}
  :host([data-ios]) #copy :is(.big,.startBtns,.sourceList,.tokenlist){justify-content:center;gap:10px;margin-block:4px}
  :host([data-ios]) #copy :is(.number,.workTime){font-size:clamp(33px,11vh,56px)}
  :host([data-ios]) #review[data-page=routing] .number{font-size:min(11vh,calc(79vw / var(--amount-width)))}
  :host([data-ios]) #copy .story{font-size:14px;line-height:1.45}
  :host([data-ios]) #copy .favoriteList{width:100%;margin:6px auto 0}
  :host([data-ios]) #copy .choiceLine{padding-block:5px}
  :host([data-ios]) .year{font-size:clamp(42px,14vh,72px)}
  :host([data-ios]) .lede{font-size:19px;margin:2px 0 6px}
  :host([data-ios]) .yearPicker{margin-top:2px}
  :host([data-ios]) .railTitles{padding-bottom:3px}
  :host([data-ios]) .cell{padding:4px 0;gap:2px;justify-items:center}
  :host([data-ios]) .cell svg{height:16px}
}
''')
  edit(assets / 'app.js', 'async function show(v) {', f'async function show(v) {{\n  if (v === "agents" && {marker}) v = "providers";')
  edit(assets / 'start.js', '  const asked = earlyView || params.get("view");', f'  const asked = earlyView || params.get("view");\n  if ({marker} && (!asked || asked === "agents")) return "providers";')
  edit(assets / 'plugins.js', '  let query = "";', f'  if ({marker}) tab = "installed";\n  let query = "";')
  line: str = '    if (e.tools?.length && !e.off && !ask) who.append(toolsLine(e.tools, e));'
  edit(assets / 'plugins.js', line, line + '\n' + (overlay / 'try_tool.js').read_text())

  edit(plugins / 'store.go', '\tleaveUsersOut(&l)\n\tpluginsList.path', '''\tleaveUsersOut(&l)
  if os.Getenv("MAGPIE_IOS_GATEWAY") == "1" {
    iosRelocateList(&l)
  }
  pluginsList.path''')
  edit(pages, 'func windowParts() (pages []pluginPage, panels []pluginPanel) {', '''func windowParts() ([]pluginPage, []pluginPanel) {
  pages, panels, _, _ := iosWindowParts()
  return pages, panels
}

func iosWindowParts() (pages []pluginPage, panels []pluginPanel, partial bool, failure error) {''')
  edit(pages, '\tl := plugin.Load()\n\t// a service another plugin\'s shares a port with runs on one of its own\n\tmoved := plugin.MovedServices(l)\n\tfor _, e := range l.Plugins {\n\t\tif e.Off {\n\t\t\tcontinue\n\t\t}\n\t\tw, only := plugin.Window(plugin.Target(e.Spec))', '''  catalog,err := plugin.IOSActiveCatalog()
  if err!=nil {return nil,nil,false,err}
  moved:=plugin.MovedServices(plugin.List{Plugins:catalog.Entries})
  for _,e:=range catalog.Entries {
    root:=catalog.Resolve(e.Spec)
    if root=="" {continue}
    w,only:=plugin.Window(root)''')
  edit(pages, '\treturn pages, panels\n}', '\treturn pages, panels, catalog.Incomplete, nil\n}')
  edit(pages, '\t\tout := pluginPages()', '''    out,panels,partial,err:=iosWindowParts()
    if err!=nil { http.Error(rw,"plugin catalog unavailable",http.StatusServiceUnavailable);return }''')
  edit(pages, '\t\t_, out := windowParts()', '''    _,out,_,err:=iosWindowParts()
    if err!=nil { http.Error(rw,"plugin catalog unavailable",http.StatusServiceUnavailable);return }''')
  edit(pages, '\t\tname := plugin.PackageName(e.Spec)', '\t\tname := plugin.PackageName(root)')
  edit(pages, 'p.Title = cmp.Or(plugin.InstalledName(e.Spec), plugin.ShortName(name))\n\t\t\t}\n\t\t\tif spec.Icon', 'p.Title = cmp.Or(plugin.InstalledName(root), plugin.ShortName(name))\n\t\t\t}\n\t\t\tif spec.Icon')
  edit(pages, 'p.Title = cmp.Or(plugin.InstalledName(e.Spec), plugin.ShortName(name))\n\t\t\t}\n\t\t\tif w.Page != nil && !only', 'p.Title = cmp.Or(plugin.InstalledName(root), plugin.ShortName(name))\n\t\t\t}\n\t\t\tif w.Page != nil && !only')
  edit(pages, '\t\twriteJSON(rw, out)\n\t})\n\tmux.HandleFunc("POST /api/plugin-pages/arrange",', """    if r.URL.Query().Get("catalog")=="1" {
      if panels==nil {panels=[]pluginPanel{}}
      rw.Header().Set("Cache-Control","no-store")
      writeJSON(rw,map[string]any{"version":1,"pages":out,"panels":panels,"incomplete":partial})
      return
    }
    writeJSON(rw,out)
  })
  mux.HandleFunc("POST /api/plugin-pages/arrange",""")
  asset: Path = gui / 'assets/pluginpages.js'
  edit(asset, '  async function load() {\n    loadPanels();', (overlay / 'catalog.js').read_text() + '  function applyPages(list) {\n', '    const nav = $("#nav");')
  edit(asset, '    const m = ev.data;', """    const m = ev.data;
    if (!current && m?.magpie === 1 && typeof m.method === 'string' && !['size','error','theme','hello'].includes(m.method)) {
      if (m.method === 'usage.v2') {
        const port = ev.ports[0]
        if (port) {
          try { port.postMessage({v:2,error:'DENIED'}) } finally { port.close() }
        }
      } else post(ev.source,{id:m.id,error:'Plugin catalog unavailable'})
      return
    }""")
  edit(asset, '    if (!p) return undefined;', '    if (!current || !p || p.gone) return undefined;')
  edit(asset, '  magpie.actions = (menu, context) => {', '  magpie.actions = (menu, context) => {\n    if (!current) return []')
  edit(asset, '  async function loadPanels() {', '  function applyPanels(list) {\n', '    panelList = list;')
  edit(asset, '    for (const b of nav.querySelectorAll("button[data-plugin-page]")) if (!keys.has(b.dataset.view)) b.remove();', '''    const buttons = new Map()
    for (const button of nav.querySelectorAll('button[data-plugin-page]')) {
      const key = button.dataset.view
      if (keys.has(key)) buttons.set(key, button)
      else button.remove()
    }''')
  edit(asset, '      let b = nav.querySelector(`button[data-plugin-page][data-view="${e.key}"]`);', '      let b = buttons.get(e.key);')
  market: Path = assets / 'plugins.js'
  edit(market, '  function drawInstalled() {', '''  function drawInstalled() {
    if (failed && mine) {
      const warning = el('div', 'pm-empty', t("Couldn't load the plugins: {error}", {error: failed}))
      const retry = el('button', 'pm-act', t('Try again'))
      retry.onclick = () => window.magpieRefreshInstalled()
      warning.append(retry)
      body.append(warning)
    }''')
  edit(market, '  async function loadMine() {', """  let installedRevision = 0
  function applyInstalled(result) {
    if (!Array.isArray(result?.plugins)) throw new Error(result?.error || '未能读取已安装插件')
    const dirty = changed('m', result) || !!failed || !mine
    mine = result
    failed = ''
    if (result.jsRoutings) state.jsRoutings = result.jsRoutings
    merge()
    return dirty
  }
  async function loadMine(catalog = true) {
    const revision = ++installedRevision
    try {
      const result = await api('plugins')
      if (revision !== installedRevision) return false
      const dirty = applyInstalled(result)
      if (catalog && dirty) window.loadPluginPages?.()
      return dirty
    } catch (e) {
      if (revision !== installedRevision) return false
      const dirty = failed !== e.message
      failed = e.message
      return dirty
    }
  }
  window.magpieRefreshInstalled = async () => {
    if (view !== 'plugins' || !await loadMine(false)) return
    if (view === 'plugins') draw()
    window.renderPluginDot?.()
  }
""", '  const ghListing =')
  edit(market, '  async function refresh() {', (overlay / 'installed.js').read_text(), '  // A plugin installed')
  edit(market, '      await refresh();\n      if (done) done();', '      if (op === "remove" || op === "batch-remove") await refresh(r, true)\n      else await refresh()\n      if (done) done();')
  edit(market, 'if (op === "update" || op === "batch-off" || op === "batch-remove") await refresh().catch(() => {});', 'if (op === "update" || op === "remove" || op === "batch-off" || op === "batch-remove") await refresh(null, true).catch(() => {});')
  edit(market, 'const mark = backAt = performance.now();', 'const revision = installedRevision; const mark = backAt = performance.now();')
  edit(market, 'if (backAt !== mark) return;', 'if (revision !== installedRevision || backAt !== mark) return;')
  edit(market, '      const mark = backAt;', '      const revision = installedRevision; const mark = backAt;')
  edit(market, 'if (backAt !== mark || view !== "plugins" || midway())', 'if (revision !== installedRevision || backAt !== mark || view !== "plugins" || midway())')
  edit(market, '      const r = await api("plugins/check", { spec });', '      const revision = installedRevision; const r = await api("plugins/check", { spec });')
  edit(market, '      if (r.state) changed("m", mine = r.state);', '      if (revision !== installedRevision) { checking = false; draw(); return }\n      if (r.state) applyInstalled(r.state)')
  store: Path = plugins / 'store.go'
  edit(store, 'func LoadChecked() (List, error) {', '''func LoadChecked() (List, error) {
  if os.Getenv("MAGPIE_IOS_GATEWAY")=="1" {return LoadNow()}''')
  edit(store, 'var fields map[string]json.RawMessage', '''return checkedListBytes(b)
}

func checkedListBytes(b []byte) (List,error) {
  var fields map[string]json.RawMessage''')
  edit(store, 'func readList() (List, error) {', '''func readList() (List, error) {
  mobile:=os.Getenv("MAGPIE_IOS_GATEWAY")=="1"
  readListFile:=readListFile
  if mobile {
    readListFile=iosReadPluginList
  }''')
  edit(store, '\t_ = json.Unmarshal(b, &l)', '''  if mobile {
    l,err=checkedListBytes(b)
    if err!=nil {return List{},err}
  } else if err:=json.Unmarshal(b,&l); err!=nil {return List{},err}''')
  edit(assets / 'plugins.js', '    if (JSON.stringify([mine, providers?.plugins]) === was) return;', '''    if (JSON.stringify([mine, providers?.plugins]) === was) return;
    window.dispatchEvent(new Event('magpie-plugin-change'))''')
  wire_friends(root)
