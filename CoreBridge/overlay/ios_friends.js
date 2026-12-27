function iosMountFriends() {
  const page = $("#view-gateway");
  const block = $("#gatewayKeysBlock");
  page.classList.add("ios-friends");
  block.hidden = !gwKeysShown();
  const add = $("#addGatewayKey");
  add.removeAttribute("data-t");
  add.textContent = "新建好友密钥";
  add.onclick = addGatewayKey;
  add.disabled = true;
  const title = el("h2", "label", "好友网关密钥");
  block.querySelector(".row-head").replaceChildren(title, add);
  const note = block.querySelector(".usage-note");
  note.removeAttribute("data-t");
  note.textContent = "新密钥默认停用。选择模型或整个供应商，关闭菜单即保存。按需设置限额，再启用并复制给朋友。密钥也可用于其他已开放的网关地址。";
  const budget = el("p", "usage-note", "密钥限额已关闭，设有限额的请求将被拒绝。请在「插件 › 内置」启用密钥限额。");
  budget.dataset.featureOff = "budget";
  note.after(budget);
  iosRenderFriends($("#gatewayKeys"));
}

async function iosCopyFriend(key, button) {
  if (button.disabled || !key.iosFriend) return;
  if (gatewayKeysBusy) return status("请等待权限保存完成。", "warn");
  button.disabled = true;
  let value;
  try {
    value = api("caller-keys/copy-key", { key: key.id, iosFriend: true }).then(out => {
      if (!button.isConnected || !out.secret || gatewayKeysBusy) throw new Error("密钥状态已变化");
      return out.secret;
    });
    if (window.ClipboardItem && navigator.clipboard?.write) {
      const text = value.then(secret => new Blob([secret], { type: "text/plain" }));
      text.catch(() => {});
      await navigator.clipboard.write([new ClipboardItem({ "text/plain": text })]);
    } else {
      const secret = await value;
      if (!copyByCommand(secret) && !await copyQuietly(secret)) throw new Error("复制失败");
    }
    flashCopied(button);
    status(`已复制 ${key.name} 的好友密钥`, "ok");
  } catch {
    status("无法复制好友密钥，请确认密钥已启用并允许访问剪贴板后重试。", "err");
  } finally {
    button.disabled = false;
  }
}

function iosRenderFriends(box) {
  const add = $("#addGatewayKey");
  add.disabled = gatewayKeys === null;
  const list = el("div", "accts gw-keys");
  box.replaceChildren(list);
  if (gatewayKeys === null) {
    const notice = el("div", "none", gatewayKeysErr ? "无法读取好友密钥，请确认本机网关可用。" : "正在读取好友密钥…");
    notice.setAttribute("role", gatewayKeysErr ? "alert" : "status");
    if (gatewayKeysErr) {
      const retry = el("button", "text", "重试");
      retry.onclick = () => { retry.disabled = true; loadGatewayKeys(); };
      notice.append(retry);
    }
    list.append(notice);
    return;
  }
  if (gatewayKeyDraft !== null) {
    const form = gatewayKeyForm();
    const name = form.querySelector("input");
    name.placeholder = "好友名称";
    name.autocomplete = "off";
    name.setAttribute("aria-label", name.placeholder);
    list.append(form);
  }
  const friends = gatewayKeys.filter(k => k.iosFriend === true && !k.lan);
  if (!friends.length && gatewayKeyDraft === null) list.append(el("div", "none", "还没有好友密钥"));
  for (const k of friends) {
    const row = el("div", "acc ios-friend");
    row.dataset.key = k.id;
    const allowed = !!k.models?.length && !k.models.includes("-");
    const state = el("span", "plan", k.off ? "已停用" : allowed ? "已启用" : "无模型权限");
    const editing = gatewayLimit?.id === k.id;
    const copy = copyCallerKeyBtn(k);
    copy.disabled = !!k.off || !allowed || editing;
    copy.setAttribute("aria-label", `复制 ${k.name} 的好友密钥`);
    const models = gatewayModelsBadge({ ...k, models: allowed ? k.models : [] });
    models.textContent = allowed ? "模型 · " + models.textContent : "选择模型或供应商";
    models.setAttribute("aria-label", models.textContent);
    const toggle = el("button", "text", k.off ? "启用" : "停用");
    toggle.disabled = !!k.off && (!allowed || editing);
    toggle.onclick = () => gatewayKeyAction(k.off ? "on-key" : "off-key", { key: k.id });
    const remove = el("button", "text remove", "撤销");
    remove.onclick = () => askGatewayKey(k, false);
    const actions = el("div", "ios-friend-actions");
    actions.append(models, gatewayLimitBadge(k), toggle, remove);
    row.append(gatewayRename(k), state, copy, actions);
    if (gatewayLimit?.id === k.id) row.append(gatewayLimitEditor(k));
    else {
      for (const used of keyUsed(k)) row.append(gatewayLimitLine(k, used));
      if (!gatewayUsageHidden) row.append(...gatewaySpendLine(k));
    }
    list.append(row);
  }
}
