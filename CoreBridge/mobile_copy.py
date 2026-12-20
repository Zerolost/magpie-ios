from __future__ import annotations

import json
import re
from pathlib import Path


LANGUAGE: re.Pattern[str] = re.compile(r'^  (zh|"zh-TW"|ja|ko|de): \{$')
ENTRY: re.Pattern[str] = re.compile(r'("(?:[^"\\]|\\.)*"):\s*("(?:[^"\\]|\\.)*")')
SLOT: re.Pattern[str] = re.compile(r'\{\w+\}')
DEVICE: re.Pattern[str] = re.compile(r'(?<!\{)\b([Cc])omputer(s?)\b(?!\})')


def check_slots(key: str, original: str, revised: str, language: str) -> None:
  before: list[str] = sorted(SLOT.findall(original))
  after: list[str] = sorted(SLOT.findall(revised))
  if before == after:
    return
  if key.startswith(('Plugins run on Bun {v}', 'Downloading Bun {v}')) and before == ['{v}'] and not after:
    return
  raise ValueError(f'Mobile wording changed placeholders: {language} {key}')


def wording(key: str, value: str, language: str) -> str:
  if ' · Alt+' in key:
    value = re.split(r'\s*·[^·]*Alt\+', value, maxsplit=1)[0]
  if language == 'ja':
    value = re.sub(r'(?: — (?:そちらで変える点は)?|。)ホバーで.*$', '', value)
    value = value.replace('ポイントするか選んだとき', '選んだとき')
    return re.sub('コンピューター?', '端末', value)
  if language == 'ko':
    value = re.sub(r'(?: — |\. )마우스를 올리면.*$', '', value)
    value = value.replace('마우스를 올리거나 선택했을 때', '선택했을 때')
    return value.replace('컴퓨터', '기기')
  if language == 'de':
    value = re.sub(r'(?: [—–] |; )für [^;]*darüberfahren$', '', value)
    value = value.replace('angezeigt oder gewählt ist', 'ausgewählt ist')
    value = value.replace('Computernamen', 'Gerätenamen').replace('Computern', 'Geräten')
    value = value.replace('Computers', 'Geräts').replace('Rechners', 'Geräts')
    value = value.replace('anderen Computer, der diesen', 'anderen Gerät, das dieses')
    value = value.replace('anderen Rechner unterscheiden, der', 'anderen Gerät unterscheiden, das')
    value = value.replace('einen anderen Computer', 'ein anderes Gerät')
    value = value.replace('ein anderer Computer', 'ein anderes Gerät').replace('Ein anderer Computer', 'Ein anderes Gerät')
    value = value.replace('anderes Gerät, der', 'anderes Gerät, das').replace('wenn der andere es erneuert', 'wenn das andere es erneuert')
    value = value.replace('Dieser Computer', 'Dieses Gerät').replace('dieser Computer', 'dieses Gerät')
    value = value.replace('diesen Computer', 'dieses Gerät').replace('Ihren Computer', 'Ihr Gerät')
    value = value.replace('der Computer ist wohl', 'das Gerät ist wohl')
    value = re.sub(r'\b(Alle|[Aa]ndere|(?:[Dd]eine|die) anderen) Computer\b', r'\1 Geräte', value)
    return re.sub(r'\b(?:Computer|Rechner)\b', 'Gerät', value)
  if language == 'en':
    value = re.sub(r'(?: — |; )hover for .+$', '', value)
    value = value.replace('the computer likely stopped mid-write', 'the write may have been interrupted')
    value = value.replace('shown while it is pointed at or picked', 'shown when selected')
    return DEVICE.sub(lambda m: ('D' if m[1] == 'C' else 'd') + 'evice' + m[2], value)
  if language in ('zh', 'zh-TW'):
    value = re.sub(r'(?: — |；|，)[悬懸]停[^。]*', '', value)
    value = value.replace('指向或选中时', '选中时').replace('指向或選取時', '選取時')
    value = value.replace('电脑在写入途中停机', '写入时意外中断').replace('電腦在寫入途中停機', '寫入時意外中斷')
    value = value.replace('这台电脑', '本机').replace('這台電腦', '本機').replace('這臺電腦', '本機')
    value = value.replace('电脑', '设备').replace('電腦', '裝置')
  return value


def apply(root: Path) -> None:
  assets: Path = root / 'internal/gui/assets'
  core: Path = assets / 'i18n.js'
  overrides: dict[str, dict[str, str]] = json.loads(Path(__file__).with_name('mobile_strings.json').read_text())
  remaining: set[str] = set(overrides)
  english: dict[str, str] = {}
  path: Path
  for path in [core, *sorted((assets / 'plugins').glob('*/i18n.js'))]:
    language: str = ''
    source: str = path.read_text()
    lines: list[str] = source.split('\n')
    for i, line in enumerate(lines):
      locale: re.Match[str] | None = LANGUAGE.fullmatch(line)
      if locale:
        language = locale[1].strip('"')
        continue
      if line.startswith('  }'):
        language = ''
      if not language or not line.lstrip().startswith('"'):
        continue
      match: re.Match[str]
      for match in reversed(list(ENTRY.finditer(line))):
        key: str = json.loads(match[1])
        original: str = json.loads(match[2])
        copy: dict[str, str] = overrides.get(key, {})
        remaining.discard(key)
        fallback: str = copy.get('en', wording(key, key, 'en'))
        if fallback != key and key not in english:
          check_slots(key, key, fallback, 'en')
          english[key] = fallback
        revised: str = copy.get(language, wording(key, original, language))
        if revised != original:
          check_slots(key, original, revised, language)
          line = line[:match.start(2)] + json.dumps(revised, ensure_ascii=False) + line[match.end(2):]
      lines[i] = line
    result: str = '\n'.join(lines)
    if result != source:
      path.write_text(result)
  if remaining:
    raise ValueError(f'Unmatched mobile wording: {sorted(remaining)}')
  lookup: str = 'function t(s, vars) {\n  let out = I18N[locale]?.[s] ?? s;'
  content: str = core.read_text()
  if content.count(lookup) != 1:
    raise ValueError('Unexpected translation lookup')
  table: str = json.dumps(english, ensure_ascii=False, indent=2)
  english_table: str = f'I18N.en = Object.assign(Object.create(null), {table});\n'
  core.write_text(content.replace(lookup, english_table + lookup.replace('?? s;', '?? I18N.en[s] ?? s;')))
