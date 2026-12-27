from __future__ import annotations

import subprocess
import sys
from typing import Sequence


device_id: str = sys.argv[1] if len(sys.argv) > 1 else ""
if not device_id:
  raise SystemExit("A simulator device ID is required")


def run_simctl(arguments: Sequence[str], timeout_seconds: int) -> bool:
  command: list[str] = ["xcrun", "simctl", *arguments]
  print("$ " + " ".join(command), flush=True)
  try:
    result: subprocess.CompletedProcess[str] = subprocess.run(
      command,
      check=False,
      stdout=subprocess.PIPE,
      stderr=subprocess.STDOUT,
      text=True,
      timeout=timeout_seconds,
    )
  except subprocess.TimeoutExpired as error:
    output: str | bytes | None = error.stdout
    if isinstance(output, bytes):
      output = output.decode("utf-8", errors="replace")
    if output:
      print(output, end="", flush=True)
    print(f"Simulator command exceeded {timeout_seconds} seconds", flush=True)
    return False
  if result.stdout:
    print(result.stdout, end="", flush=True)
  if result.returncode != 0:
    print(f"Simulator command exited {result.returncode}", flush=True)
    return False
  return True


if run_simctl(["bootstatus", device_id, "-b"], 300):
  raise SystemExit(0)

print("Simulator boot did not become ready; resetting this CI simulator once", flush=True)
run_simctl(["shutdown", device_id], 60)
if not run_simctl(["erase", device_id], 180):
  raise SystemExit("Simulator reset failed after the initial boot timeout")
if not run_simctl(["boot", device_id], 120):
  raise SystemExit("Simulator reboot failed after the initial boot timeout")
if not run_simctl(["bootstatus", device_id, "-b"], 480):
  raise SystemExit("Simulator did not reach System App readiness after one reset")
