set -euo pipefail
set +x
declare ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
if [[ "${1:-}" != unsigned ]]; then
  printf '%s\n' 'Usage: bash ci/full/package.sh unsigned; signing is local only' >&2
  exit 2
fi
declare archive="$ROOT/build/full/MagpieFull-unsigned.xcarchive"
declare output="$ROOT/build/full/dist/unsigned"
declare payload="$ROOT/build/full/unsigned-package"
test ! -e "$archive"
test ! -e "$payload"
mkdir -p "$output" "$payload/Payload"
xcodebuild archive \
  -project MagpieFull.xcodeproj \
  -scheme MagpieFull \
  -configuration Release \
  -destination 'generic/platform=iOS' \
  -archivePath "$archive" \
  -derivedDataPath "$ROOT/build/full/DerivedData-unsigned" \
  MAGPIE_BUNDLE_ID="${MAGPIE_BUNDLE_ID:-com.magpie.client}" \
  CURRENT_PROJECT_VERSION="${GITHUB_RUN_NUMBER:-1}.${GITHUB_RUN_ATTEMPT:-1}" \
  SWIFT_COMPILATION_MODE=wholemodule SWIFT_OPTIMIZATION_LEVEL=-Osize \
  DEAD_CODE_STRIPPING=YES STRIP_INSTALLED_PRODUCT=YES \
  CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO CODE_SIGN_IDENTITY=''
declare app="$archive/Products/Applications/Magpie.app"
test -s "$app/Info.plist"
test -s "$app/Magpie"
xcrun lipo "$app/Magpie" -verify_arch arm64
python3 - "$app" <<'PY'
from typing import Any
from pathlib import Path
import sys
app: Any = Path(sys.argv[1])
if list(app.rglob('embedded.mobileprovision')):
  raise SystemExit('Unexpected provisioning profile in unsigned product')
PY
ditto "$app" "$payload/Payload/Magpie.app"
declare ipa="$output/MagpieFull-unsigned.ipa"
test ! -e "$ipa"
declare compressor
compressor="$(command -v 7zz || command -v 7z || true)"
if [[ -n "$compressor" ]] && python3 -c 'import pathlib,sys; sys.exit(any(p.is_symlink() for p in pathlib.Path(sys.argv[1]).rglob("*")))' "$payload"; then
  (cd "$payload" && "$compressor" a -tzip -mm=Deflate -mx=9 -mfb=258 -mpass=15 -mmt=1 "$ipa" Payload)
  (cd "$payload" && "$compressor" a -tzip -mm=Deflate -mx=9 -mfb=128 -mpass=10 -mmt=1 "$payload/alternative.zip" Payload)
  python3 ci/full/smallest.py "$payload/Payload" "$ipa" "$payload/alternative.zip"
else
  (cd "$payload" && /usr/bin/zip -9qryX "$ipa" Payload)
fi
python3 - "$ipa" <<'PY'
from pathlib import Path
import sys
import zipfile
with zipfile.ZipFile(Path(sys.argv[1])) as archive:
  if any(item.compress_type not in (zipfile.ZIP_STORED, zipfile.ZIP_DEFLATED) for item in archive.infolist()):
    raise SystemExit('Unexpected IPA compression method')
  name: str
  for name in ('Magpie', 'PlugIns/MagpieShare.appex/MagpieShare'):
    if not (archive.getinfo('Payload/Magpie.app/' + name).external_attr >> 16) & 0o100:
      raise SystemExit(f'Missing execute permission for {name}')
  if archive.testzip() is not None:
    raise SystemExit('Damaged IPA entry')
PY
python3 ci/full/manifest.py "$ipa" unsigned
printf '%s\n' 'Unsigned IPA verified. It must be signed before installation.'
