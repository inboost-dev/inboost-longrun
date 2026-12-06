#!/usr/bin/env bash
# Independent cross-platform release builder for InBoost LongRun Community Edition (BSL 1.1).
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST_DIR="$ROOT_DIR/dist"
BIN_NAME="inboost-longrun"

cd "$ROOT_DIR"

tmp_idx=""
cleanup_idx() {
  if [ -n "$tmp_idx" ] && [ -f "$tmp_idx" ]; then
    cp "$tmp_idx" "$ROOT_DIR/skills.index.json" || true
    rm -f "$tmp_idx"
  fi
}
trap cleanup_idx EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

echo "[1/5] Running go vet, go test, and skills.sh/action manifest checks..."
go vet ./...
go test ./...
if ! command -v python3 >/dev/null 2>&1; then
  echo "Error: python3 is required to validate manifests and build release archives." >&2
  exit 1
fi
if [ -x "$ROOT_DIR/skills.sh" ]; then
  "$ROOT_DIR/skills.sh" list >/dev/null
  tmp_idx="$(mktemp)"
  cp "$ROOT_DIR/skills.index.json" "$tmp_idx"
  "$ROOT_DIR/skills.sh" index >/dev/null
  if ! diff -q "$tmp_idx" "$ROOT_DIR/skills.index.json" >/dev/null 2>&1; then
    cp "$tmp_idx" "$ROOT_DIR/skills.index.json"
    rm -f "$tmp_idx"
    tmp_idx=""
    echo "Error: skills.index.json is out of date. Run ./skills.sh index and commit it." >&2
    exit 1
  fi
  rm -f "$tmp_idx"
  tmp_idx=""
fi
trap - EXIT INT TERM
diff -ruN "$ROOT_DIR/skills" "$ROOT_DIR/plugins/inboost-longrun/skills"
diff -q "$ROOT_DIR/LICENSE" "$ROOT_DIR/plugins/inboost-longrun/LICENSE"
diff -q "$ROOT_DIR/LICENSE" "$ROOT_DIR/packaging/npm/LICENSE"
diff -q "$ROOT_DIR/NOTICE" "$ROOT_DIR/packaging/npm/NOTICE"
python3 - "$ROOT_DIR" <<'PY'
import json, pathlib, re, sys
root = pathlib.Path(sys.argv[1])
mcp_go = (root / "mcp.go").read_text(encoding="utf-8")
m = re.search(r'communityVersion\s*=\s*"([^"]+)"', mcp_go)
assert m, "communityVersion not found in mcp.go"
ver = m.group(1)

skills_meta = json.loads((root / ".skills.json").read_text(encoding="utf-8"))
assert skills_meta.get("version") == ver, f".skills.json version {skills_meta.get('version')} != {ver}"
json.loads((root / "skills.index.json").read_text(encoding="utf-8"))
mkt = json.loads((root / ".claude-plugin/marketplace.json").read_text(encoding="utf-8"))
assert mkt.get("plugins", [{}])[0].get("version") == ver, "marketplace.json plugin version mismatch"
plug = json.loads((root / "plugins/inboost-longrun/.claude-plugin/plugin.json").read_text(encoding="utf-8"))
assert plug.get("version") == ver, f"plugin.json version {plug.get('version')} != {ver}"
json.loads((root / "plugins/inboost-longrun/.mcp.json").read_text(encoding="utf-8"))
srv = json.loads((root / "server.json").read_text(encoding="utf-8"))
assert srv.get("version") == ver, f"server.json version {srv.get('version')} != {ver}"
npm = json.loads((root / "packaging/npm/package.json").read_text(encoding="utf-8"))
assert npm.get("version") == ver, f"package.json version {npm.get('version')} != {ver}"
feat = json.loads((root / "packaging/devcontainer/inboost-longrun/devcontainer-feature.json").read_text(encoding="utf-8"))
assert feat.get("version") == ver, f"devcontainer-feature.json version {feat.get('version')} != {ver}"
hb = (root / "packaging/homebrew/inboost-longrun.rb").read_text(encoding="utf-8")
assert f'version "{ver}"' in hb, f"Homebrew formula missing version {ver}"
json.loads((root / "examples/mcp/claude_code.mcp.json").read_text(encoding="utf-8"))
json.loads((root / "examples/mcp/cursor.mcp.json").read_text(encoding="utf-8"))
json.loads((root / "examples/mcp/antigravity.mcp.json").read_text(encoding="utf-8"))
json.loads((root / "examples/mcp/vscode_copilot.mcp.json").read_text(encoding="utf-8"))
assert (root / "action.yml").is_file()
assert (root / "examples/github-actions/inboost-ci.yml").is_file()
assert (root / "examples/demo/run_demo.sh").is_file()
assert (root / "examples/demo/run_sample.sh").is_file()
PY

rm -rf "$DIST_DIR"
mkdir -p "$DIST_DIR"

echo "[2/5] Building static cross-platform binaries (CGO_ENABLED=0)..."
build_one() {
  local goos="$1"
  local goarch="$2"
  local out="$3"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -ldflags="-s -w" -trimpath -o "$DIST_DIR/$out" .
  chmod 0755 "$DIST_DIR/$out"
  echo "  ✓ Built $out"
}

build_one linux amd64 "${BIN_NAME}-linux-amd64"
build_one linux arm64 "${BIN_NAME}-linux-arm64"
build_one darwin arm64 "${BIN_NAME}-darwin-arm64"
build_one darwin amd64 "${BIN_NAME}-darwin-amd64"
build_one windows amd64 "${BIN_NAME}-windows-amd64.exe"

cp "$DIST_DIR/${BIN_NAME}-linux-amd64" "$DIST_DIR/${BIN_NAME}"
chmod 0755 "$DIST_DIR/${BIN_NAME}"
cp "$DIST_DIR/${BIN_NAME}-windows-amd64.exe" "$DIST_DIR/${BIN_NAME}.exe"
chmod 0755 "$DIST_DIR/${BIN_NAME}.exe"

cat <<'EOF' > "$DIST_DIR/${BIN_NAME}-darwin"
#!/usr/bin/env sh
self="$0"
if command -v readlink >/dev/null 2>&1; then
  resolved="$(readlink -f "$self" 2>/dev/null || printf '%s' "$self")"
  self="$resolved"
fi
DIR="$(CDPATH= cd -- "$(dirname -- "$self")" && pwd)"
ARCH="$(uname -m)"
if [ "$ARCH" = "arm64" ] || [ "$ARCH" = "aarch64" ]; then
  exec "$DIR/inboost-longrun-darwin-arm64" "$@"
else
  exec "$DIR/inboost-longrun-darwin-amd64" "$@"
fi
EOF
chmod 0755 "$DIST_DIR/${BIN_NAME}-darwin"

echo "[3/5] Verifying host binary & 9-tool Lightweight MCP surface..."
HOST_OS="$(go env GOOS)"
HOST_ARCH="$(go env GOARCH)"
HOST_BIN="$DIST_DIR/${BIN_NAME}-${HOST_OS}-${HOST_ARCH}"
[ "$HOST_OS" = "windows" ] && HOST_BIN="${HOST_BIN}.exe"

if [ "$HOST_OS" = "linux" ] && command -v ldd >/dev/null 2>&1; then
  ldd_out="$(ldd "$HOST_BIN" 2>&1 || true)"
  if printf '%s\n' "$ldd_out" | grep -qE "not a dynamic executable|statically linked"; then
    echo "  ✓ Verified static binary (0 libc dependencies)"
  else
    echo "ERROR: Expected static binary, but ldd reported dynamic dependencies on $HOST_BIN: $ldd_out" >&2
    exit 1
  fi
fi
ver_out="$("$HOST_BIN" version)"
printf '%s\n' "$ver_out" | grep -q "ACTIVE"
echo "  ✓ Verified version output"

python3 - "$HOST_BIN" <<'PY'
import json, subprocess, sys
bin_path = sys.argv[1]
reqs = "\n".join([
    json.dumps({"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2024-11-05", "capabilities": {}, "clientInfo": {"name": "smoke", "version": "1.0"}}}),
    json.dumps({"jsonrpc": "2.0", "method": "notifications/initialized"}),
    json.dumps({"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": {}}),
]) + "\n"
proc = subprocess.run([bin_path], input=reqs, text=True, capture_output=True, timeout=10, check=True)
tools = []
for line in proc.stdout.splitlines():
    s = line.strip()
    if not s.startswith("{"):
        continue
    msg = json.loads(s)
    if msg.get("id") == 2:
        tools = [t["name"] for t in msg.get("result", {}).get("tools", [])]
        break
expected = {"l0_env_probe", "l0_search_symbols", "l0_view_outline", "l0_read_slice", "l0_clean_test_log", "l0_verify_syntax", "l0_verify_edit_scope", "l0_run_test", "l0_savings_report"}
if len(tools) != len(expected) or set(tools) != expected:
    raise SystemExit(f"ERROR: expected exact 9 tools {sorted(expected)}, got {sorted(tools)}")
print("  ✓ Verified exact 9 passive L0 MCP tools")
PY

if command -v strings >/dev/null 2>&1; then
  if strings "$HOST_BIN" | grep -qE "net/http\.|crypto/tls\."; then
    echo "ERROR: Unexpected network/TLS package symbols found in binary!" >&2
    exit 1
  fi
  echo "  ✓ Verified 0 network/TLS package symbols in binary"
fi

echo "[4/5] Copying docs & installer and creating release archives..."
cp "$ROOT_DIR/LICENSE" "$DIST_DIR/LICENSE"
cp "$ROOT_DIR/NOTICE" "$DIST_DIR/NOTICE"
cp "$ROOT_DIR/GO_LICENSE" "$DIST_DIR/GO_LICENSE"
cp "$ROOT_DIR/README.md" "$DIST_DIR/README.md"
cp "$ROOT_DIR/SECURITY.md" "$DIST_DIR/SECURITY.md"
cp "$ROOT_DIR/inboost_rules.md" "$DIST_DIR/inboost_rules.md"
cp "$ROOT_DIR/inboost_rules_cli.md" "$DIST_DIR/inboost_rules_cli.md"
cp "$ROOT_DIR/install.sh" "$DIST_DIR/install.sh"
mkdir -p "$DIST_DIR/docs"
cp "$ROOT_DIR/docs/AGY_SETUP.md" "$DIST_DIR/docs/AGY_SETUP.md"
cp "$ROOT_DIR/docs/GITHUB_ACTIONS_SETUP.md" "$DIST_DIR/docs/GITHUB_ACTIONS_SETUP.md"
cp "$ROOT_DIR/docs/BENCHMARKS.md" "$DIST_DIR/docs/BENCHMARKS.md"
cp "$ROOT_DIR/docs/SECURITY_REVIEW.md" "$DIST_DIR/docs/SECURITY_REVIEW.md"
chmod 0644 "$DIST_DIR/LICENSE" "$DIST_DIR/NOTICE" "$DIST_DIR/GO_LICENSE" "$DIST_DIR/README.md" "$DIST_DIR/SECURITY.md" "$DIST_DIR/inboost_rules.md" "$DIST_DIR/inboost_rules_cli.md" "$DIST_DIR/docs/"*.md
chmod 0755 "$DIST_DIR/install.sh"

COMMON_FILES=(
  LICENSE
  NOTICE
  GO_LICENSE
  README.md
  SECURITY.md
  inboost_rules.md
  inboost_rules_cli.md
  install.sh
  docs/AGY_SETUP.md
  docs/GITHUB_ACTIONS_SETUP.md
  docs/BENCHMARKS.md
  docs/SECURITY_REVIEW.md
)

MTIME_EPOCH="${SOURCE_DATE_EPOCH:-1796515200}"
TAR_FLAGS=()
if tar --help 2>/dev/null | grep -q -- '--sort='; then
  TAR_FLAGS=(--sort=name "--mtime=@${MTIME_EPOCH}" --owner=0 --group=0 --numeric-owner)
fi

tar ${TAR_FLAGS[@]+"${TAR_FLAGS[@]}"} -cf - -C "$DIST_DIR" "${BIN_NAME}" "${COMMON_FILES[@]}" | gzip -n > "$DIST_DIR/${BIN_NAME}-community-linux-x86_64.tar.gz"
tar ${TAR_FLAGS[@]+"${TAR_FLAGS[@]}"} -cf - -C "$DIST_DIR" "${BIN_NAME}-linux-arm64" "${COMMON_FILES[@]}" | gzip -n > "$DIST_DIR/${BIN_NAME}-community-linux-arm64.tar.gz"
tar ${TAR_FLAGS[@]+"${TAR_FLAGS[@]}"} -cf - -C "$DIST_DIR" "${BIN_NAME}-darwin" "${BIN_NAME}-darwin-arm64" "${BIN_NAME}-darwin-amd64" "${COMMON_FILES[@]}" | gzip -n > "$DIST_DIR/${BIN_NAME}-community-macos.tar.gz"

python3 - "$DIST_DIR" "$MTIME_EPOCH" <<'PY'
import datetime, pathlib, sys, zipfile
dist = pathlib.Path(sys.argv[1])
dt = datetime.datetime.fromtimestamp(int(sys.argv[2]), datetime.timezone.utc)
dt_tuple = (dt.year, dt.month, dt.day, dt.hour, dt.minute, dt.second)
win_files = [
    "inboost-longrun.exe", "LICENSE", "NOTICE", "GO_LICENSE", "README.md", "SECURITY.md",
    "inboost_rules.md", "inboost_rules_cli.md",
    "docs/AGY_SETUP.md",
    "docs/GITHUB_ACTIONS_SETUP.md", "docs/BENCHMARKS.md", "docs/SECURITY_REVIEW.md",
]
with zipfile.ZipFile(dist / "inboost-longrun-community-windows-x86_64.zip", "w", zipfile.ZIP_DEFLATED) as zf:
    for name in win_files:
        zi = zipfile.ZipInfo(name, date_time=dt_tuple)
        mode = 0o100755 if name.endswith(".exe") else 0o100644
        zi.external_attr = (mode & 0xFFFF) << 16
        zf.writestr(zi, (dist / name).read_bytes(), compress_type=zipfile.ZIP_DEFLATED)
PY

echo "[5/5] Generating SHA256SUMS..."
(
  cd "$DIST_DIR"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum \
      "${BIN_NAME}-community-linux-x86_64.tar.gz" \
      "${BIN_NAME}-community-linux-arm64.tar.gz" \
      "${BIN_NAME}-community-macos.tar.gz" \
      "${BIN_NAME}-community-windows-x86_64.zip" > SHA256SUMS
  else
    shasum -a 256 \
      "${BIN_NAME}-community-linux-x86_64.tar.gz" \
      "${BIN_NAME}-community-linux-arm64.tar.gz" \
      "${BIN_NAME}-community-macos.tar.gz" \
      "${BIN_NAME}-community-windows-x86_64.zip" > SHA256SUMS
  fi
)
echo "✓ Release artifacts ready in $DIST_DIR"
