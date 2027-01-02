from pathlib import Path


def apply(root: Path) -> None:
  overlay: Path = Path(__file__).parent / 'overlay'
  assets: Path = root / 'internal/gui/assets'
  gateway: Path = assets / 'plugins/gateway'
  client: Path = gateway / 'client.js'
  keys: Path = gateway / 'keys.js'
  access: Path = root / 'internal/access/access.go'
  changes: dict[Path, str] = {}

  def edit(path: Path, old: str, new: str, count: int = 1) -> None:
    text: str = changes[path] if path in changes else path.read_text()
    if text.count(old) != count:
      raise RuntimeError(f'Unexpected friend keys patch anchor in {path}: {old[:60]}')
    changes[path] = text.replace(old, new)

  for name in ('Key', 'Change'):
    anchor: str = f'type {name} struct {{'
    edit(access, anchor, anchor + '\n\tIOSFriend bool `json:"iosFriend,omitempty"`')
  edit(access, 'if action == "add-key" {\n\t\tid, err := random(12)', '''if action == "add-key" {
\t\tif in.IOSFriend && (in.Group != "" || in.Secret != "" || in.ReadOnly || in.Browser) {
\t\t\treturn "", errors.New("请为好友单独生成密钥")
\t\t}
\t\tid, err := random(12)''')
  edit(access, '\t\tkeys = append(keys, k)\n\t\tif from := groupSource', '''\t\tif in.IOSFriend {
\t\t\tk.IOSFriend, k.Off = true, true
\t\t\tk.Models, k.MCP = []string{NoModels}, []string{NoMCP}
\t\t\tsecret = ""
\t\t}
\t\tkeys = append(keys, k)
\t\tif from := groupSource''')
  edit(access, '\t\tdefaultKey := keys[i].LAN || keys[i].ID == settings.Ref().LANKeyID', '''\t\tdefaultKey := keys[i].LAN || keys[i].ID == settings.Ref().LANKeyID
\t\tif in.IOSFriend {
\t\t\tk := keys[i]
\t\t\tif !k.IOSFriend || defaultKey {
\t\t\t\treturn "", errors.New("请选择好友密钥")
\t\t\t}
\t\t\tswitch action {
\t\t\tcase "off-key", "remove-key", "rename-key", "models-key", "limit-key", "reset-limit-key":
\t\t\tcase "on-key", "copy-key":
\t\t\t\tif len(k.Models) == 0 || slices.Contains(k.Models, NoModels) {
\t\t\t\t\treturn "", errors.New("请先选择允许使用的模型或供应商")
\t\t\t\t}
\t\t\t\tif k.Off && action == "copy-key" {
\t\t\t\t\treturn "", errors.New("请先启用好友密钥")
\t\t\t\t}
\t\t\tdefault:
\t\t\t\treturn "", errors.New("好友密钥不支持此操作")
\t\t\t}
\t\t}''')
  edit(access, '\t\t\tkeys[i].Models = ms', '''\t\t\tif in.IOSFriend && len(ms) == 0 {
\t\t\t\tms = []string{NoModels}
\t\t\t}
\t\t\tkeys[i].Models = ms''')
  edit(client, 'function gwKeysShown() {\n  return !!(', '''const iosFriends = gwParams.get("friends") === "1" && gwParams.get("view") === "gateway" &&
  ["127.0.0.1", "localhost", "[::1]"].includes(location.hostname);

function gwKeysShown() {
  return iosFriends || !!(''')
  edit(client, '      $("#foldConnect").append', '''      if (iosFriends) iosMountFriends();
      $("#foldConnect").append''')
  edit(client, '  renderGateway();\n  renderGatewayPrefs();', '''  if (iosFriends) return;
  renderGateway();
  renderGatewayPrefs();''')
  edit(client, 'function renderGatewayPrefs() {', 'function renderGatewayPrefs() {\n  if (iosFriends) return;')
  edit(client, '  page.classList.add("loading");', '''  if (iosFriends) return;
  page.classList.add("loading");''')
  edit(client, '    held() {', '    held() {\n      if (iosFriends) return;')
  edit(client, '    render() {\n      followGateway();', '    render() {\n      if (iosFriends) return refreshGatewayKeys();\n      followGateway();')
  edit(client, '    calls() {', '    calls() {\n      if (iosFriends) return;')
  edit(keys, '  connectKeyID = id;', '  if (iosFriends) return;\n  connectKeyID = id;')
  edit(keys, '    const out = await api("caller-keys/" + action, body);', '''    if (iosFriends) body.iosFriend = true;
    const out = await api("caller-keys/" + action, body);''')
  edit(keys, '  const box = $("#gatewayKeys");', '''  const box = $("#gatewayKeys");
  if (iosFriends) return iosRenderFriends(box);''')
  edit(keys, '  fields.append(name, own);', '''  fields.append(name);
  if (!iosFriends) fields.append(own);''')
  edit(keys, '  bar.append(...gatewayGroupDraftPick(),', '  bar.append(...(iosFriends ? [] : gatewayGroupDraftPick()),')
  edit(keys, '    status(t(mine ? "Gateway key created.', '    if (iosFriends) status("已创建停用的好友密钥，请设置权限后启用。", "ok");\n    else status(t(mine ? "Gateway key created.')
  edit(keys, '      const out = await api("caller-keys/copy-key", { key: k.id });', '''      if (iosFriends) return await iosCopyFriend(k, cp);
      const out = await api("caller-keys/copy-key", { key: k.id });''')
  edit(keys, '    const opts = [{ v: "", name: "All models", note: "Any model and any account, now and later" },', '''    const opts = iosFriends ? [] : [{ v: "", name: "All models", note: "Any model and any account, now and later" },''')
  edit(keys, '    openProtoMenu(b, opts, [...ms, ...as], (picked) => {', '''    if (iosFriends && !opts.length) return status("没有可选模型，请先配置供应商。", "warn");
    openProtoMenu(b, opts, [...ms, ...as], (picked) => {''')
  edit(keys, '        const out = await gatewayKeyAction("models-key", { key: k.id, models: pickedModels });', '''        if (iosFriends && !pickedModels.length) pickedModels = ["-"];
        const out = await gatewayKeyAction("models-key", { key: k.id, models: pickedModels });
        if (iosFriends) {
          if (out) status(pickedModels[0] === "-" ? "已禁止使用所有模型。" : "已更新可用模型。", "ok");
          return;
        }''')
  edit(keys, '    loading.open(models, accounts, groups, bare);', '''    if (iosFriends) loading.open(models, [], [], bare);
    else loading.open(models, accounts, groups, bare);''')
  changes[keys] += '\n' + (overlay / 'ios_friends.js').read_text()
  css: Path = assets / 'app.css'
  changes[css] = css.read_text() + '\n' + (overlay / 'ios_friends.css').read_text()
  test: str = 'ios_friend_keys_test.go'
  changes[root / 'internal/gui' / test] = (overlay / test).read_text()
  for path, content in changes.items():
    path.write_text(content)
