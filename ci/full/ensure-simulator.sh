set -euo pipefail

test -d "${DEVELOPER_DIR:?}"
xcodebuild -version
runtime='com.apple.CoreSimulator.SimRuntime.iOS-18-5'
show_ios18_status() {
  xcrun simctl list --json | python3 -c '
import json,sys
state: dict = json.load(sys.stdin)
runtime: str = sys.argv[1]
ready: bool = any(r.get("isAvailable") and r.get("identifier")==runtime for r in state["runtimes"])
phone: bool = any(d.get("isAvailable") and d.get("name","").startswith("iPhone") for d in state["devices"].get(runtime,[]))
print("available" if ready and phone else "needs-device" if ready else "missing")
' "$runtime"
}
state="$(show_ios18_status)"
if [[ "$state" == missing ]]; then
  df -h "$RUNNER_TEMP"
  xcodebuild -downloadPlatform iOS -buildVersion 18.5
fi
for ((step=0; step<24; step++)); do
  state="$(show_ios18_status)"
  if [[ "$state" == available ]]; then
    printf '%s\n' 'iOS 18.5 iPhone simulator available'
    exit 0
  fi
  if [[ "$state" == needs-device && -z "${device_created:-}" ]]; then
    xcrun simctl create 'iPhone 16 Pro' com.apple.CoreSimulator.SimDeviceType.iPhone-16-Pro "$runtime"
    device_created=yes
  fi
  sleep 5
done
printf '%s\n' 'iOS 18.5 iPhone simulator unavailable' >&2
exit 1
