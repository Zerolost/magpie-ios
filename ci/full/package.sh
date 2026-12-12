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
(cd "$payload" && /usr/bin/zip -qry "$output/MagpieFull-unsigned.ipa" Payload)
python3 ci/full/manifest.py "$output/MagpieFull-unsigned.ipa" unsigned
printf '%s\n' 'Unsigned IPA verified. It must be signed before installation.'
