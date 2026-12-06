#!/usr/bin/env bash
# Read-only Before/After demo for InBoost LongRun Community Edition.
set -euo pipefail

DEMO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${DEMO_DIR}/../.." && pwd)"
TMP_BUILD_DIR=""
cleanup() {
  if [ -n "$TMP_BUILD_DIR" ]; then
    rm -rf "$TMP_BUILD_DIR"
  fi
}
trap cleanup EXIT

find_bin() {
  local os arch host_bin
  os="$(uname -s)"
  arch="$(uname -m)"
  case "$os:$arch" in
    Linux:x86_64|Linux:amd64) host_bin="${ROOT_DIR}/dist/inboost-longrun-linux-amd64" ;;
    Linux:aarch64|Linux:arm64) host_bin="${ROOT_DIR}/dist/inboost-longrun-linux-arm64" ;;
    Darwin:arm64|Darwin:aarch64) host_bin="${ROOT_DIR}/dist/inboost-longrun-darwin-arm64" ;;
    Darwin:x86_64|Darwin:amd64) host_bin="${ROOT_DIR}/dist/inboost-longrun-darwin-amd64" ;;
    *) host_bin="" ;;
  esac
  if [ -n "$host_bin" ] && [ -x "$host_bin" ]; then
    echo "$host_bin"
    return 0
  fi
  if [ -x "${ROOT_DIR}/inboost-longrun" ]; then
    echo "${ROOT_DIR}/inboost-longrun"
    return 0
  fi
  if command -v inboost-longrun >/dev/null 2>&1; then
    command -v inboost-longrun
    return 0
  fi
  if command -v go >/dev/null 2>&1; then
    TMP_BUILD_DIR="$(mktemp -d)"
    (cd "$ROOT_DIR" && CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o "${TMP_BUILD_DIR}/inboost-longrun" .)
    echo "${TMP_BUILD_DIR}/inboost-longrun"
    return 0
  fi
  echo "Error: inboost-longrun binary not found and 'go' is unavailable." >&2
  exit 1
}

if ! command -v python3 >/dev/null 2>&1; then
  echo "Error: python3 is required to run this demo." >&2
  exit 1
fi

BIN="$(find_bin)"
cd "$DEMO_DIR"
SAMPLE_PY="sample_service.py"

echo "================================================================="
echo " InBoost LongRun Community — Observable Before/After Demo"
echo " Binary: ${BIN}"
echo "================================================================="
"$BIN" version | head -n 4

echo ""
echo "--- [1/4] Environment Probe (l0_env_probe / env) ---"
"$BIN" env "$ROOT_DIR" | head -n 10

echo ""
echo "--- [2/4] Scoped Search & Bounded Slice Read (search + read) ---"
"$BIN" search BillingLedger . --glob "*.py"
"$BIN" read "$SAMPLE_PY" --symbol BillingLedger --max 12

echo ""
echo "--- [3/4] Structure Outline (l0_view_outline vs Full File) ---"
raw_lines=$(wc -l < "$SAMPLE_PY" | tr -d ' ')
raw_bytes=$(wc -c < "$SAMPLE_PY" | tr -d ' ')

outline_out=$(python3 -B - "$SAMPLE_PY" "$BIN" <<'PY'
import json, subprocess, sys
reqs = "\n".join([
    json.dumps({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {}}),
    json.dumps({"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": {"name": "l0_view_outline", "arguments": {"file_path": sys.argv[1]}}}),
]) + "\n"
proc = subprocess.run([sys.argv[2]], input=reqs, text=True, capture_output=True, check=True)
resp = json.loads(proc.stdout.strip().splitlines()[-1])
print(resp["result"]["content"][0]["text"])
PY
)
outline_lines=$(printf '%s\n' "$outline_out" | wc -l | tr -d ' ')
outline_bytes=$(printf '%s' "$outline_out" | wc -c | tr -d ' ')

echo "Full file read : ${raw_lines} lines (${raw_bytes} bytes)"
echo "L0 outline MCP : ${outline_lines} lines (${outline_bytes} bytes)"
printf '%s\n' "$outline_out" | head -n 14

echo ""
echo "--- [4/4] Verbose Test Failure Compression (run / Test Crusher) ---"
set +e
raw_test_out=$(python3 -B test_sample_service.py 2>&1)
raw_test_rc=$?
crushed_test_out=$("$BIN" run python3 -B test_sample_service.py 2>&1)
crushed_test_rc=$?
set -e

raw_test_lines=$(printf '%s\n' "$raw_test_out" | wc -l | tr -d ' ')
raw_test_bytes=$(printf '%s' "$raw_test_out" | wc -c | tr -d ' ')
crushed_test_lines=$(printf '%s\n' "$crushed_test_out" | wc -l | tr -d ' ')
crushed_test_bytes=$(printf '%s' "$crushed_test_out" | wc -c | tr -d ' ')

echo "Raw unittest output      : exit=${raw_test_rc}, ${raw_test_lines} lines (${raw_test_bytes} bytes)"
echo "InBoost L0 run output    : exit=${crushed_test_rc}, ${crushed_test_lines} lines (${crushed_test_bytes} bytes)"
printf '%s\n' "$crushed_test_out"
echo "================================================================="
