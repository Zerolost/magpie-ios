from pathlib import Path


EDITOR: str = '''const iosEditor = () => !!document.getElementById("magpie-ios-native-shell");
const iosFields = new WeakMap();
function iosField(node, row, key) {
  const active = document.activeElement, old = iosFields.get(active);
  iosFields.set(node, { row, key });
  if (old?.row !== row || old.key !== key || active.tagName !== node.tagName) return;
  old.next = node;
  if (key === 1 && node.tagName === "TEXTAREA" && active.value === row[1]) {
    node.value = active.value;
    node.rows = active.rows;
    node.classList.toggle("bad", active.classList.contains("bad"));
  }
}
function iosReveal(node, focus = false) {
  if (!node?.isConnected) return;
  if (focus) node.focus(NO_SCROLL);
  const body = node.closest(".mnames, .ebody");
  if (!body || !body.clientHeight) return;
  const r = node.getBoundingClientRect(), s = body.getBoundingClientRect();
  const scale = s.height / body.offsetHeight;
  if (!(scale > 0)) return;
  const top = s.top + body.clientTop * scale, bottom = top + body.clientHeight * scale;
  const delta = r.top < top ? r.top - top : Math.min(r.top - top, Math.max(0, r.bottom - bottom));
  if (Math.abs(delta) >= 0.5) body.scrollTop += delta / scale;
  modalMark(node);
}
function iosHeaderEditor(hints) {
  const box = el("div", "headers"), adds = el("div", "hadds"), cache = new WeakMap();
  const render = box.render = () => {
    const lines = draft.headers.map(row => {
      if (!cache.has(row)) cache.set(row, make(row));
      return cache.get(row)();
    });
    replaceKeeping(box, [...lines, adds]);
    replaceKeeping(adds, [add, pre, ...buttons.filter(([h]) => !draft.headers.some(r => (r[0] || "").trim().toLowerCase() === h.toLowerCase())).map(([, b]) => b)]);
  };
  function make(row) {
    const line = el("div", "pair"), top = el("div", "hhead"), side = el("div", "side");
    const name = input(row[0], t("Header-Name")), j = el("button", "text", "{ }"), del = el("button", "text danger", "×");
    iosField(name, row, 0);
    name.oninput = () => { row[0] = name.value; };
    del.title = t("Remove header");
    del.onclick = () => {
      const i = draft.headers.indexOf(row);
      if (i < 0) return;
      draft.headers.splice(i, 1);
      render();
      modalMark(box.children[i]);
    };
    side.append(j, del);
    top.append(name, side);
    line.append(top);
    let valCtl, expanded;
    j.onclick = () => {
      const focused = document.activeElement === valCtl;
      row[2] = !row[2];
      if (!row[2]) row[1] = minifyJSON(row[1]);
      sync();
      iosReveal(valCtl, focused);
    };
    function sync() {
      if (name.value !== row[0]) name.value = row[0];
      if (expanded === !!row[2]) {
        if (valCtl.value !== row[1] && (!expanded || valCtl.value !== prettyJSON(row[1]))) {
          valCtl.value = expanded ? prettyJSON(row[1]) : row[1];
          valCtl.classList.toggle("bad", expanded && looksJSON(row[1]) && !parses(row[1]));
        }
        return line;
      }
      expanded = !!row[2];
      valCtl?.remove();
      VALUE_CONTROL
      iosField(valCtl, row, 1);
      j.title = expanded ? t("Collapse to one line") : t("Edit as JSON");
      j.classList.toggle("on", expanded);
      line.classList.toggle("col", expanded);
      top.style.display = expanded ? "" : "contents";
      if (expanded) line.append(valCtl); else top.insertBefore(valCtl, side);
      return line;
    }
    return sync;
  }
  const add = el("button", "text", t("+ Add header")), pre = el("button", "text hpresets", t("Presets"));
  const append = h => {
    draft.headers.push([h, "", false]);
    render();
    iosReveal(adds.previousElementSibling.querySelectorAll("input")[h ? 1 : 0], !!h);
  };
  add.onclick = () => append("");
  PRESETS
  const buttons = hints.map(h => {
    const b = el("button", "text", "+ " + h);
    b.title = t("Add the {h} header; its value is yours to fill in", { h });
    b.onclick = () => append(h);
    return [h, b];
  });
  render();
  return box;
}
'''


def apply(root: Path) -> None:
  assets: Path = root / 'internal/gui/assets'
  app: Path = assets / 'app.js'
  keys: Path = assets / 'plugins/gateway/keys.js'
  changes: dict[Path, str] = {path: path.read_text() for path in (app, keys)}

  def edit(path: Path, old: str, new: str) -> None:
    if changes[path].count(old) != 1:
      raise RuntimeError(f'Unexpected editor patch anchor in {path}: {old[:70]}')
    changes[path] = changes[path].replace(old, new)

  source: str = changes[app]
  start: int = source.index('function headerEditor(hints = []) {')
  value: str = source[source.index('if (row[2]) {', start):source.index('      const side = ', start)].strip()
  preset: str = source[source.index('pre.onclick = ', start):source.index('    adds.append(pre);', start)].strip()
  editor: str = EDITOR.replace('VALUE_CONTROL', value).replace('PRESETS', preset)
  signature: str = 'function headerEditor(hints = []) {'
  edit(app, signature, editor + signature + '\n  if (iosEditor()) return iosHeaderEditor(hints);')
  edit(app, '  ta.value = draft.extraBody || "";', '''  ta.value = draft.extraBody || "";
  if (iosEditor()) iosField(ta, draft, "extraBody");''')
  edit(app, '  d.replaceChildren(content);', '''  const nextField = !fresh && iosFields.get(active)?.next;
  const fieldState = nextField && content.contains(nextField) && active.value === nextField.value
    ? [active.selectionStart, active.selectionEnd, active.selectionDirection, active.scrollTop, active.scrollLeft] : null;
  d.replaceChildren(content);''')
  edit(app, '  let focus = keyID && content.querySelector', '  let focus = fieldState && nextField || keyID && content.querySelector')
  edit(app, '  finally { modalRefocus = false; }', '''  finally { modalRefocus = false; }
  if (fieldState && focus === document.activeElement) {
    focus.setSelectionRange(...fieldState.slice(0, 3));
    focus.scrollTop = fieldState[3];
    focus.scrollLeft = fieldState[4];
  }''')
  edit(app, '      const drawHeaders = () => {\n        hbox.replaceChildren();', '''      const mobileRows = iosEditor();
      let addRow;
      const drawHeaders = () => {
        if (!mobileRows) hbox.replaceChildren();
        else if (addRow) for (const child of [...hbox.children]) if (child !== addRow) child.remove();''')
  edit(app, '            box.oninput = () => { r[n] = box.value; takeHeaders(); };', '''            if (mobileRows) iosField(box, r, n);
            box.oninput = () => { r[n] = box.value; takeHeaders(); };''')
  edit(app, '          del.onclick = (e) => { e.preventDefault(); hrows[id].splice(i, 1); takeHeaders(); drawHeaders(); };', '''          del.onclick = (e) => {
            e.preventDefault();
            hrows[id].splice(hrows[id].indexOf(r), 1);
            takeHeaders();
            if (mobileRows) line.remove(); else drawHeaders();
          };''')
  edit(app, '        hrows[id].forEach((r, i) => {', '        const appendHeader = r => {')
  edit(app, '''          hbox.append(line);
        });
        const add = el("button", "text action mheader-add", t("+ Add header"));''', '''          hbox.insertBefore(line, addRow || null);
          return k;
        };
        hrows[id].forEach(appendHeader);
        if (addRow) return;
        const add = el("button", "text action mheader-add", t("+ Add header"));''')
  edit(app, '        hbox.append(add);\n      };\n      if (p.takesModelHeaders)', '''        if (mobileRows) {
          addRow = add;
          add.onclick = e => {
            e.preventDefault();
            const r = ["", "", false];
            hrows[id].push(r);
            iosReveal(appendHeader(r), true);
          };
        }
        hbox.append(add);
      };
      if (p.takesModelHeaders)''')
  edit(keys, '  const draw = (at = -1) => {\n    box.replaceChildren();', '''  const mobileRows = iosEditor();
  let footer;
  const draw = (at = -1) => {
    if (!mobileRows) box.replaceChildren();''')
  edit(keys, '    rows.forEach((row, i) => {\n      const line = el("div", "pair");', '''    const appendAlias = row => {
      const line = el("div", "pair");''')
  edit(keys, '      del.onclick = (e) => { e.stopPropagation(); rows.splice(i, 1); draw(); check(); };', '''      del.onclick = e => {
        e.stopPropagation();
        rows.splice(rows.indexOf(row), 1);
        if (mobileRows) line.remove(); else draw();
        check();
      };''')
  edit(keys, '''      box.append(line);
    });
    const add = el("button", "text", t("Add a name"));''', '''      box.insertBefore(line, footer || null);
      return name;
    };
    if (mobileRows && footer) {
      const b = box.children[at]?.querySelector(".alias-pick");
      if (!b) return;
      b.title = rows[at][1];
      b.classList.toggle("set", !!b.title);
      b.replaceChildren(...modelButton("", pick(rows[at])).childNodes);
      iosReveal(b, true);
      return;
    }
    rows.forEach(appendAlias);
    const add = el("button", "text", t("Add a name"));''')
  edit(keys, '    adds.append(add);\n    box.append(adds);', '''    if (mobileRows) {
      footer = adds;
      add.onclick = e => {
        e.stopPropagation();
        const row = ["", ""];
        rows.push(row);
        check();
        iosReveal(appendAlias(row), true);
      };
    }
    adds.append(add);
    box.append(adds);''')
  for path, text in changes.items():
    path.write_text(text)
