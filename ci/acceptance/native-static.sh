#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

swift_list="$(mktemp)"
trap 'rm -f "$swift_list"' EXIT
python3 > "$swift_list" <<'PY'
from pathlib import Path
for root in ("Native", "MagpieApp", "MagpieShare", "MagpieWidgets", "Tests"):
  for path in sorted(Path(root).rglob("*.swift")):
    if any(part in {".git", "build"} for part in path.parts):
      continue
    print(path.as_posix())
PY
swift_sources=()
while IFS= read -r swift_file; do
  swift_sources+=("$swift_file")
done < "$swift_list"
if [[ "${#swift_sources[@]}" -eq 0 ]]; then
  printf '%s\n' 'No Swift sources were discovered' >&2
  exit 1
fi
for swift_file in "${swift_sources[@]}"; do
  swiftc -parse "$swift_file"
done

ruby -ryaml -e '
project = YAML.load_file("project.yml")
abort("project.yml is not a mapping") unless project.is_a?(Hash)
targets = project.fetch("targets")
abort("unexpected Xcode targets") unless targets.keys.sort == ["Magpie", "MagpieShare"]
app = targets.fetch("Magpie")
share = targets.fetch("MagpieShare")
abort("Magpie target is not an iOS application") unless app["type"] == "application" && app["platform"] == "iOS"
abort("MagpieShare target is not an iOS extension") unless share["type"] == "app-extension" && share["platform"] == "iOS"
dependency = app.fetch("dependencies").find { |item| item["target"] == "MagpieShare" }
abort("MagpieShare is not embedded in Magpie") unless dependency && dependency["embed"] == true
abort("Magpie scheme is missing") unless project.dig("schemes", "Magpie", "build", "targets").keys.sort == ["Magpie", "MagpieShare"]
%w[MagpieApp/UI MagpieApp/Core MagpieShare].each do |path|
  abort("project source path is missing: #{path}") unless File.directory?(path)
end
'

python3 - <<'PY'
import plistlib
from pathlib import Path

paths = (
    Path("MagpieApp/Info.plist"),
    Path("MagpieApp/MagpieApp.entitlements"),
    Path("MagpieShare/Info.plist"),
    Path("MagpieShare/MagpieShare.entitlements"),
)
for path in paths:
    with path.open("rb") as stream:
        value = plistlib.load(stream)
    if not isinstance(value, dict):
        raise SystemExit(f"property list root is not a dictionary: {path}")
app = plistlib.loads(paths[0].read_bytes())
schemes = [scheme for item in app.get("CFBundleURLTypes", []) for scheme in item.get("CFBundleURLSchemes", [])]
if "magpie" not in schemes:
    raise SystemExit("Magpie URL scheme is missing")
PY

if [[ "${GITHUB_ACTIONS:-}" == true ]]; then
  export DEVELOPER_DIR=/Applications/Xcode_26.3.app/Contents/Developer
fi
xcodebuild -version
simulator_sdk="$(xcrun --sdk iphonesimulator --show-sdk-path)"
compiler=(-typecheck -parse-as-library -swift-version 5 -sdk "$simulator_sdk" -target "$(uname -m)-apple-ios16.0-simulator")
xcrun swiftc "${compiler[@]}" -module-name MagpieWidgets -application-extension MagpieWidgets/Widgets.swift Native/NativeWidgetCard.swift Native/NativeRequestStatistics.swift Native/NativeWidgetSnapshot.swift
xcrun swiftc "${compiler[@]}" -module-name Magpie -D DEBUG -import-objc-header Native/Magpie-Bridging-Header.h Native/*.swift
