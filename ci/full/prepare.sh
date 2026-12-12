set -euo pipefail
set +x
declare ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

case "${1:-}" in
  source)
    python3 - <<'PY'
from pathlib import Path
import os
import re
bundle_id: str = os.environ.get('MAGPIE_BUNDLE_ID', 'com.magpie.client')
if not re.fullmatch(r'[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+', bundle_id):
  raise SystemExit('MAGPIE_BUNDLE_ID must be a valid reverse-DNS bundle identifier')
revision: str = Path('UPSTREAM_SHA').read_text().strip()
if not re.fullmatch('[0-9a-f]{40}', revision):
  raise SystemExit('UPSTREAM_SHA must contain one full lowercase commit SHA')
PY
    declare revision="$(tr -d '\r\n' < UPSTREAM_SHA)"
    test ! -e build/upstream
    mkdir -p build/upstream
    git -C build/upstream init --quiet
    git -C build/upstream remote add origin https://github.com/yetone/magpie.git
    git -C build/upstream -c protocol.file.allow=never fetch --quiet --no-tags --depth=1 origin "$revision"
    git -C build/upstream checkout --quiet --detach FETCH_HEAD
    test "$(git -C build/upstream rev-parse HEAD)" = "$revision"
    test -z "$(git -C build/upstream status --porcelain)"
    test -s build/upstream/go.mod
    printf 'Verified upstream %s\n' "$revision"
    ;;
  build)
    test "$(uname -s)" = Darwin
    test -d "${DEVELOPER_DIR:?Set an explicit installed Xcode path}"
    xcodebuild -version
    xcrun --sdk iphoneos --show-sdk-version
    xcrun --sdk iphonesimulator --show-sdk-version
    go version
    declare revision="$(tr -d '\r\n' < UPSTREAM_SHA)"
    test "$(git -C build/upstream rev-parse HEAD)" = "$revision"
    UPSTREAM_DIR=build/upstream ./CoreBridge/build.sh
    test -s build/core/MagpieCore.xcframework/Info.plist
    test "$(git -C build/upstream rev-parse HEAD)" = "$revision"
    python3 - <<'PY'
from typing import Any
from pathlib import Path
import plistlib
import platform
path: Path = Path('build/core/MagpieCore.xcframework')
info: dict[str, Any] = plistlib.loads((path / 'Info.plist').read_bytes())
libs: Any = info.get('AvailableLibraries', [])
if not any((x.get('SupportedPlatform') == 'ios' and (not x.get('SupportedPlatformVariant')) and ('arm64' in x.get('SupportedArchitectures', [])) for x in libs)):
  raise SystemExit('Missing real-device arm64 core slice')
simulator_cpu: str = platform.machine()
if not any((x.get('SupportedPlatform') == 'ios' and x.get('SupportedPlatformVariant') == 'simulator' and (simulator_cpu in x.get('SupportedArchitectures', []))) for x in libs):
  raise SystemExit('Missing simulator core slice matching the runner architecture')
PY
    declare generator="${RUNNER_TEMP:?}/magpie-full-xcodegen"
    test ! -e "$generator"
    mkdir -p "$generator"
    git -C "$generator" init --quiet
    git -C "$generator" remote add origin https://github.com/yonaskolb/XcodeGen.git
    declare generator_revision=21ac9944b0ab546a07422dbed86f33dd2ebd76f8
    git -C "$generator" -c protocol.file.allow=never fetch --quiet --no-tags --depth=1 origin "$generator_revision"
    git -C "$generator" checkout --quiet --detach FETCH_HEAD
    test "$(git -C "$generator" rev-parse HEAD)" = "$generator_revision"
    test -s "$generator/Package.resolved"
    swift build --package-path "$generator" -c release --product xcodegen --disable-automatic-resolution
    git -C "$generator" diff --exit-code -- Package.resolved
    "$generator/.build/release/xcodegen" --version
    PATH="$generator/.build/release:$PATH" xcodegen generate --spec project-full.yml
    test -s MagpieFull.xcodeproj/project.pbxproj
    xcodebuild -list -project MagpieFull.xcodeproj
    ;;
  *)
    printf '%s\n' 'Usage: bash ci/full/prepare.sh source|build' >&2
    exit 2
    ;;
esac
