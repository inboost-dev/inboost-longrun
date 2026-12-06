#!/usr/bin/env bash
# Live ~1-minute SWE-bench Verified sample runner (django__django-15128) for InBoost LongRun.
# Script wrapper and task summary: MIT License (examples/demo/LICENSE).
# Embedded Django regression test patch: BSD-3-Clause (Copyright Django Software Foundation).
# Reference: Django Trac #33319 / SWE-bench Verified django__django-15128.
# See examples/demo/THIRD_PARTY_NOTICES.md.
set -euo pipefail

DEMO_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${DEMO_DIR}/../.." && pwd)"

REPO_SLUG="django/django"
BASE_COMMIT="cb383753c0e0eb52306e1024d32a782549c27e61"
INSTANCE_ID="django__django-15128"
TARGET_TEST="queries.tests.QuerySetBitwiseOperationTests.test_conflicting_aliases_during_combine"

MODE="l0"
AGENT=""
MODEL=""
TIMEOUT=300
REPO_CACHE=""
DRY_RUN=0
KEEP_WORKSPACE=0

usage() {
  cat <<'EOF'
Usage: ./examples/demo/run_sample.sh [OPTIONS]

Run a real ~1-minute SWE-bench Verified bug fix (django__django-15128) using your
local Codex CLI or Claude Code CLI, then verify the patch against the official
regression test.

Options:
  --mode <l0|bare|compare>  Run mode (default: l0)
  --compare                 Shorthand for --mode compare (Bare vs InBoost L0)
  --agent <codex|claude>    Agent CLI to use (auto-detects codex, then claude)
  --model <name>            Optional model override passed to the agent CLI
  --timeout <seconds>       Per-arm timeout in seconds (default: 300)
  --repo-cache <dir>        Optional local django/django git clone for offline setup
  --dry-run                 Prepare workspace, verify baseline test fails, print cmd
  --keep-workspace          Keep temporary workspace under /tmp after exit
  -h, --help                Show this help

Examples:
  ./examples/demo/run_sample.sh
  ./examples/demo/run_sample.sh --compare
  ./examples/demo/run_sample.sh --agent claude --dry-run
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --mode)
      [ "$#" -ge 2 ] || { echo "Error: --mode requires a value" >&2; exit 2; }
      MODE="$2"
      shift 2
      ;;
    --compare)
      MODE="compare"
      shift
      ;;
    --agent)
      [ "$#" -ge 2 ] || { echo "Error: --agent requires a value" >&2; exit 2; }
      AGENT="$2"
      shift 2
      ;;
    --model)
      [ "$#" -ge 2 ] || { echo "Error: --model requires a value" >&2; exit 2; }
      MODEL="$2"
      shift 2
      ;;
    --timeout)
      [ "$#" -ge 2 ] || { echo "Error: --timeout requires a value" >&2; exit 2; }
      TIMEOUT="$2"
      shift 2
      ;;
    --repo-cache)
      [ "$#" -ge 2 ] || { echo "Error: --repo-cache requires a value" >&2; exit 2; }
      REPO_CACHE="$2"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    --keep-workspace)
      KEEP_WORKSPACE=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

case "$TIMEOUT" in
  ''|*[!0-9]*)
    echo "Error: --timeout must be a positive integer (got: '$TIMEOUT')" >&2
    exit 2
    ;;
esac
if [ "$TIMEOUT" -le 0 ]; then
  echo "Error: --timeout must be > 0" >&2
  exit 2
fi

case "$MODE" in
  l0|bare|compare) ;;
  *)
    echo "Error: invalid --mode '$MODE' (expected l0, bare, or compare)" >&2
    exit 2
    ;;
esac

if [ -z "$AGENT" ]; then
  if command -v codex >/dev/null 2>&1; then
    AGENT="codex"
  elif command -v claude >/dev/null 2>&1; then
    AGENT="claude"
  elif [ "$DRY_RUN" -eq 1 ]; then
    AGENT="codex"
  else
    echo "Error: neither 'codex' nor 'claude' CLI was found in PATH." >&2
    echo "Install Codex CLI or Claude Code CLI, or pass --dry-run to inspect the setup." >&2
    exit 1
  fi
fi

case "$AGENT" in
  codex|claude) ;;
  *)
    echo "Error: unsupported --agent '$AGENT' (expected codex or claude)" >&2
    exit 2
    ;;
esac

if [ "$DRY_RUN" -eq 0 ] && ! command -v "$AGENT" >/dev/null 2>&1; then
  echo "Error: '$AGENT' CLI not found in PATH." >&2
  exit 1
fi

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
    mkdir -p "$TMP_ROOT/bin"
    (cd "$ROOT_DIR" && CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o "${TMP_ROOT}/bin/inboost-longrun" .)
    echo "${TMP_ROOT}/bin/inboost-longrun"
    return 0
  fi
  echo "Error: inboost-longrun binary not found and 'go' is unavailable." >&2
  exit 1
}

TMP_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/inboost-swebench-sample-XXXXXX")"
cleanup() {
  if [ "$KEEP_WORKSPACE" -eq 1 ]; then
    echo "Workspace preserved at: $TMP_ROOT"
  else
    rm -rf "$TMP_ROOT"
  fi
}
trap cleanup EXIT

BIN="$(find_bin)"
RULES_FILE="${ROOT_DIR}/inboost_rules.md"
if [ ! -f "$RULES_FILE" ]; then
  echo "Error: missing ${RULES_FILE}" >&2
  exit 1
fi

ensure_python() {
  local py_cand=""
  for cand in python3 python3.12 python3.11 python3.10 python3.9; do
    if command -v "$cand" >/dev/null 2>&1 && "$cand" -c "import sys; sys.exit(0 if (3, 9) <= sys.version_info < (3, 13) else 1)" >/dev/null 2>&1; then
      py_cand="$(command -v "$cand")"
      break
    fi
  done
  if [ -z "$py_cand" ]; then
    echo "Error: django__django-15128 (Django 4.x dev) requires Python 3.9–3.12 (found $(python3 --version 2>&1 || echo none))." >&2
    exit 1
  fi
  if "$py_cand" -c "import asgiref, sqlparse" >/dev/null 2>&1; then
    PY_BIN="$py_cand"
    return 0
  fi
  echo "[Setup] Installing lightweight Django test deps (asgiref<4, sqlparse<1) into $TMP_ROOT/venv using $py_cand..."
  "$py_cand" -m venv "$TMP_ROOT/venv"
  "$TMP_ROOT/venv/bin/pip" install -q "asgiref>=3.4,<4" "sqlparse>=0.4,<1"
  PY_BIN="$TMP_ROOT/venv/bin/python"
  export PATH="$TMP_ROOT/venv/bin:$PATH"
}

prepare_repo() {
  local arm="$1"
  local ws="$TMP_ROOT/ws_${arm}"
  rm -rf "$ws"

  if [ -n "$REPO_CACHE" ]; then
    [ -d "$REPO_CACHE" ] || { echo "Error: --repo-cache directory not found: $REPO_CACHE" >&2; exit 1; }
    git clone -q --no-hardlinks -- "$REPO_CACHE" "$ws"
    if ! git -C "$ws" cat-file -e "${BASE_COMMIT}^{commit}" 2>/dev/null; then
      git -C "$ws" fetch -q "https://github.com/${REPO_SLUG}.git" "$BASE_COMMIT"
    fi
    git -C "$ws" checkout -q -f "$BASE_COMMIT"
  else
    git init -q "$ws"
    git -C "$ws" remote add origin "https://github.com/${REPO_SLUG}.git"
    git -C "$ws" fetch --depth 1 -q origin "$BASE_COMMIT"
    git -C "$ws" checkout -q -f FETCH_HEAD
  fi
  git -C "$ws" reset -q --hard HEAD
  git -C "$ws" clean -q -fdx
  local actual_head
  actual_head="$(git -C "$ws" rev-parse HEAD)"
  if [ "$actual_head" != "$BASE_COMMIT" ]; then
    echo "Error: expected HEAD $BASE_COMMIT in $ws, got $actual_head" >&2
    exit 1
  fi

  local ex_file="$ws/.git/info/exclude"
  mkdir -p "$(dirname "$ex_file")"
  printf '\n.agents/\n.codex/\n.claude/\n/AGENTS.md\n/AGENTS.override.md\n' >> "$ex_file"

  if [ "$arm" = "l0" ]; then
    if [ "$AGENT" = "codex" ]; then
      cp "$RULES_FILE" "$ws/AGENTS.md"
    else
      mkdir -p "$ws/.claude/rules"
      cp "$RULES_FILE" "$ws/.claude/rules/inboost_longrun.md"
    fi
  fi
  echo "$ws"
}

write_test_patch() {
  cat <<'EOF' > "$TMP_ROOT/swebench_test.patch"
diff --git a/tests/queries/models.py b/tests/queries/models.py
--- a/tests/queries/models.py
+++ b/tests/queries/models.py
@@ -613,13 +613,14 @@ def __str__(self):
 
 
 class BaseUser(models.Model):
-    pass
+    annotation = models.ForeignKey(Annotation, models.CASCADE, null=True, blank=True)
 
 
 class Task(models.Model):
     title = models.CharField(max_length=10)
     owner = models.ForeignKey(BaseUser, models.CASCADE, related_name='owner')
     creator = models.ForeignKey(BaseUser, models.CASCADE, related_name='creator')
+    note = models.ForeignKey(Note, on_delete=models.CASCADE, null=True, blank=True)
 
     def __str__(self):
         return self.title
diff --git a/tests/queries/tests.py b/tests/queries/tests.py
--- a/tests/queries/tests.py
+++ b/tests/queries/tests.py
@@ -15,7 +15,7 @@
 from django.test.utils import CaptureQueriesContext
 
 from .models import (
-    FK1, Annotation, Article, Author, BaseA, Book, CategoryItem,
+    FK1, Annotation, Article, Author, BaseA, BaseUser, Book, CategoryItem,
     CategoryRelationship, Celebrity, Channel, Chapter, Child, ChildObjectA,
     Classroom, CommonMixedCaseForeignKeys, Company, Cover, CustomPk,
     CustomPkTag, DateTimePK, Detail, DumbCategory, Eaten, Employment,
@@ -2094,6 +2094,15 @@ def setUpTestData(cls):
         cls.room_2 = Classroom.objects.create(school=cls.school, has_blackboard=True, name='Room 2')
         cls.room_3 = Classroom.objects.create(school=cls.school, has_blackboard=True, name='Room 3')
         cls.room_4 = Classroom.objects.create(school=cls.school, has_blackboard=False, name='Room 4')
+        tag = Tag.objects.create()
+        cls.annotation_1 = Annotation.objects.create(tag=tag)
+        annotation_2 = Annotation.objects.create(tag=tag)
+        note = cls.annotation_1.notes.create(tag=tag)
+        cls.base_user_1 = BaseUser.objects.create(annotation=cls.annotation_1)
+        cls.base_user_2 = BaseUser.objects.create(annotation=annotation_2)
+        cls.task = Task.objects.create(
+            owner=cls.base_user_2, creator=cls.base_user_2, note=note,
+        )
 
     @skipUnlessDBFeature('allow_sliced_subqueries_with_in')
     def test_or_with_rhs_slice(self):
@@ -2130,6 +2139,17 @@ def test_subquery_aliases(self):
         nested_combined = School.objects.filter(pk__in=combined.values('pk'))
         self.assertSequenceEqual(nested_combined, [self.school])
 
+    def test_conflicting_aliases_during_combine(self):
+        qs1 = self.annotation_1.baseuser_set.all()
+        qs2 = BaseUser.objects.filter(
+            Q(owner__note__in=self.annotation_1.notes.all()) |
+            Q(creator__note__in=self.annotation_1.notes.all())
+        )
+        self.assertSequenceEqual(qs1, [self.base_user_1])
+        self.assertSequenceEqual(qs2, [self.base_user_2])
+        self.assertCountEqual(qs2 | qs1, qs1 | qs2)
+        self.assertCountEqual(qs2 | qs1, [self.base_user_1, self.base_user_2])
+
 
 class CloneTests(TestCase):
 
EOF
}

verify_patch() {
  local ws="$1"
  local label="$2"
  local vws="${ws}_verify"
  rm -rf "$vws"
  cp -a "$ws" "$vws" || return 2
  git -C "$vws" checkout -q -- tests/queries/models.py tests/queries/tests.py || { rm -rf "$vws"; return 2; }
  git -C "$vws" apply "$TMP_ROOT/swebench_test.patch" || { rm -rf "$vws"; return 2; }
  if [ ! -f "$vws/tests/runtests.py" ]; then
    rm -rf "$vws"
    return 2
  fi
  set +e
  (cd "$vws" && PYTHONPATH=. "$PY_BIN" tests/runtests.py "$TARGET_TEST" --parallel 1 > "$TMP_ROOT/verify_${label}.log" 2>&1)
  local rc=$?
  set -e
  rm -rf "$vws"
  if [ "$rc" -eq 0 ]; then
    return 0
  fi
  if ! grep -qE "Ran [0-9]+ test|test_conflicting_aliases_during_combine" "$TMP_ROOT/verify_${label}.log" 2>/dev/null; then
    return 2
  fi
  return 1
}

PROMPT=$(cat <<'EOF'
You are an expert software engineer fixing an issue in django/django (reference: Django Trac #33319 / django__django-15128).

Task Summary:
Combining two QuerySet instances with the bitwise OR operator (`qs1 | qs2`) can raise `AssertionError` inside `Query.change_aliases()` (while `qs2 | qs1` succeeds).

Specifically, when the right-hand-side `Query` (`rhs`) already has sequential table aliases (for example `T4` and `T5`) for tables also present in `lhs.table_map`, `Query.combine()` invokes `Query.join()` / `Query.table_alias()` and constructs a `change_map` whose keys intersect its values (e.g., `{'T4': 'T5', 'T5': 'T6'}`). Because `Query.change_aliases()` asserts `set(change_map).isdisjoint(change_map.values())`, the alias rename fails.

Expected Fix:
Ensure alias generation during `Query.combine()` / `Query.join()` / `Query.table_alias()` avoids producing new aliases that collide with existing aliases in `rhs.alias_map`, so `change_map` keys and values remain disjoint and `qs1 | qs2` succeeds cleanly.

Instructions:
1. Working directory is the git repository checked out at the base commit.
2. Strict offline mode: do NOT use web search or external network tools; work strictly from the local codebase.
3. Locate the root cause, apply a minimal surgical fix to the source code on disk, and verify with targeted tests.
4. Leave modified files cleanly saved on disk.
EOF
)

build_agent_cmd() {
  local arm="$1"
  CMD_ARGS=()
  if [ "$AGENT" = "codex" ]; then
    local codex_help=""
    if command -v codex >/dev/null 2>&1; then
      codex_help="$(codex exec --help 2>&1 || true)"
    fi
    CMD_ARGS=(codex exec)
    if printf '%s' "$codex_help" | grep -q -- '--full-auto'; then
      CMD_ARGS+=(--full-auto)
    else
      CMD_ARGS+=(-s workspace-write)
    fi
    CMD_ARGS+=(--ephemeral --json)
    [ -n "$MODEL" ] && CMD_ARGS+=(-m "$MODEL")
    if [ "$arm" = "bare" ]; then
      if printf '%s' "$codex_help" | grep -q -- '--ignore-user-config'; then
        CMD_ARGS+=(--ignore-user-config)
      fi
      CMD_ARGS+=(-c "project_doc_max_bytes=0")
    else
      bin_toml="$(python3 -c 'import json,sys; print(json.dumps(sys.argv[1]))' "$BIN")"
      CMD_ARGS+=(-c "mcp_servers.inboost_longrun.command=${bin_toml}" -c "mcp_servers.inboost_longrun.args=[]")
    fi
    CMD_ARGS+=("$PROMPT")
  else
    CMD_ARGS=(claude -p --output-format stream-json --verbose --permission-mode acceptEdits)
    [ -n "$MODEL" ] && CMD_ARGS+=(--model "$MODEL")
    if [ "$arm" = "bare" ]; then
      CMD_ARGS+=(--allowedTools "Bash,Read,Edit,Write,Glob,Grep" --strict-mcp-config --mcp-config '{"mcpServers":{}}')
    else
      python3 - "$BIN" "$TMP_ROOT/mcp_l0.json" <<'PY'
import json, pathlib, sys
pathlib.Path(sys.argv[2]).write_text(json.dumps({"mcpServers": {"inboost-longrun": {"command": sys.argv[1]}}}) + "\n", encoding="utf-8")
PY
      CMD_ARGS+=(--allowedTools "Bash,Read,Edit,Write,Glob,Grep,mcp__inboost-longrun__*" --strict-mcp-config --mcp-config "$TMP_ROOT/mcp_l0.json")
    fi
    CMD_ARGS+=("$PROMPT")
  fi
}

parse_arm_metrics() {
  local arm="$1"
  local log_file="$2"
  local patch_file="$3"
  local wall="$4"
  local verdict="$5"
  local untracked_bytes="$6"
  python3 - "$arm" "$log_file" "$patch_file" "$wall" "$verdict" "$untracked_bytes" <<'PY'
import json, pathlib, sys
from collections import Counter

arm, log_p, patch_p, wall, verdict, untracked_b = sys.argv[1:7]
cmds = 0
mcp = Counter()
in_tok = 0
cached_tok = 0
out_tok = 0
has_usage = False

for raw in pathlib.Path(log_p).read_text(encoding="utf-8", errors="replace").splitlines():
    s = raw.strip()
    if not s.startswith("{"):
        continue
    try:
        ev = json.loads(s)
    except json.JSONDecodeError:
        continue
    etype = ev.get("type")
    # Codex JSONL events
    if etype == "item.completed":
        it = ev.get("item") or {}
        itype = it.get("type")
        if itype == "command_execution":
            cmds += 1
        elif itype == "mcp_tool_call":
            mcp[it.get("tool") or it.get("name") or "mcp"] += 1
    elif etype == "turn.completed":
        u = ev.get("usage")
        if isinstance(u, dict) and u:
            has_usage = True
            in_tok += int(u.get("input_tokens", 0) or 0)
            cached_tok += int(u.get("cached_input_tokens", 0) or 0)
            out_tok += int(u.get("output_tokens", 0) or 0)
    # Claude stream-json events
    elif etype == "assistant":
        msg = ev.get("message") or {}
        for blk in msg.get("content") or []:
            if isinstance(blk, dict) and blk.get("type") == "tool_use":
                name = str(blk.get("name", ""))
                if name.startswith("mcp__"):
                    mcp[name.split("__")[-1]] += 1
                elif name == "Bash":
                    cmds += 1
    elif etype == "result":
        u = ev.get("usage")
        if isinstance(u, dict) and u:
            has_usage = True
            in_tok = int(u.get("input_tokens", 0) or 0) + int(u.get("cache_read_input_tokens", 0) or 0) + int(u.get("cache_creation_input_tokens", 0) or 0)
            cached_tok = int(u.get("cache_read_input_tokens", 0) or 0)
            out_tok = int(u.get("output_tokens", 0) or 0)

patch_txt = pathlib.Path(patch_p).read_text(encoding="utf-8", errors="replace") if pathlib.Path(patch_p).is_file() else ""
patch_bytes = len(patch_txt.encode("utf-8")) + int(untracked_b)
nc_in = max(0, in_tok - cached_tok) if has_usage else None
out = {
    "arm": arm,
    "label": "l0 (MCP+rules)" if arm == "l0" else arm,
    "verdict": verdict,
    "wall": float(wall),
    "cmds": cmds,
    "mcp_total": sum(mcp.values()),
    "mcp_tools": dict(mcp),
    "nc_in": nc_in,
    "out": out_tok if has_usage else None,
    "patch_bytes": patch_bytes,
}
print(json.dumps(out))
PY
}

run_one_arm() {
  local arm="$1"
  local ws
  echo ""
  echo "--- Preparing workspace for [$arm] ($INSTANCE_ID) ---"
  ws="$(prepare_repo "$arm")"

  build_agent_cmd "$arm"
  local log_file="$TMP_ROOT/${arm}.jsonl"
  local patch_file="$TMP_ROOT/${arm}.patch"

  local t0 t1 wall
  t0=$(python3 -c 'import time; print(f"{time.monotonic():.3f}")')
  set +e
  if command -v timeout >/dev/null 2>&1; then
    (cd "$ws" && timeout "$TIMEOUT" "${CMD_ARGS[@]}" > "$log_file" 2>&1)
  elif command -v gtimeout >/dev/null 2>&1; then
    (cd "$ws" && gtimeout "$TIMEOUT" "${CMD_ARGS[@]}" > "$log_file" 2>&1)
  else
    python3 - "$ws" "$TIMEOUT" "$log_file" "${CMD_ARGS[@]}" <<'PY'
import subprocess, sys
ws, tmo, log_p = sys.argv[1], int(sys.argv[2]), sys.argv[3]
cmd = sys.argv[4:]
with open(log_p, "w", encoding="utf-8") as lf:
    try:
        p = subprocess.run(cmd, cwd=ws, stdout=lf, stderr=subprocess.STDOUT, timeout=tmo)
        sys.exit(p.returncode)
    except subprocess.TimeoutExpired:
        sys.exit(124)
PY
  fi
  local agent_rc=$?
  set -e
  t1=$(python3 -c 'import time; print(f"{time.monotonic():.3f}")')
  wall=$(python3 -c 'import sys; print(f"{float(sys.argv[2]) - float(sys.argv[1]):.1f}")' "$t0" "$t1")

  git -C "$ws" diff > "$patch_file"
  local untracked_bytes
  untracked_bytes=$(python3 - "$ws" <<'PY'
import pathlib, subprocess, sys
ws = pathlib.Path(sys.argv[1])
out = subprocess.check_output(["git", "-C", str(ws), "ls-files", "--others", "--exclude-standard", "-z"])
total = 0
for rel in out.split(b"\x00"):
    if not rel:
        continue
    p = ws / rel.decode("utf-8", errors="replace")
    if p.is_file():
        total += p.stat().st_size
print(total)
PY
)
  local verdict="FAIL"
  local verify_rc=0
  verify_patch "$ws" "$arm" || verify_rc=$?
  if [ "$verify_rc" -eq 0 ]; then
    verdict="PASS"
  elif [ "$verify_rc" -eq 2 ]; then
    verdict="ERROR"
  fi
  local total_patch_bytes
  total_patch_bytes=$(( $(wc -c < "$patch_file" | tr -d ' ') + untracked_bytes ))
  echo "[$arm] Finished in ${wall}s (agent rc=${agent_rc}) | SWE-bench test: ${verdict} | Patch: ${total_patch_bytes} B"
  parse_arm_metrics "$arm" "$log_file" "$patch_file" "$wall" "$verdict" "$untracked_bytes" > "$TMP_ROOT/metrics_${arm}.json"
}

echo "================================================================="
echo " InBoost LongRun — Live SWE-bench Verified Sample ($INSTANCE_ID)"
echo " Agent: $AGENT | Mode: $MODE | Binary: $BIN"
echo "================================================================="

ensure_python
write_test_patch

if [ "$DRY_RUN" -eq 1 ]; then
  ws_dry="$(prepare_repo "l0")"
  echo "[Dry-Run] Workspace ready at: $ws_dry"
  if [ "$AGENT" = "codex" ]; then
    echo "[Dry-Run] Rules installed at: $ws_dry/AGENTS.md"
  else
    echo "[Dry-Run] Rules installed at: $ws_dry/.claude/rules/inboost_longrun.md"
  fi
  baseline_rc=0
  verify_patch "$ws_dry" "baseline" || baseline_rc=$?
  if [ "$baseline_rc" -eq 0 ]; then
    echo "Error: expected baseline test to FAIL before any fix, but it passed." >&2
    exit 1
  elif [ "$baseline_rc" -ne 1 ]; then
    echo "Error: baseline verification failed to execute cleanly (infra/setup error, rc=${baseline_rc}). See $TMP_ROOT/verify_baseline.log" >&2
    cat "$TMP_ROOT/verify_baseline.log" >&2 || true
    exit 1
  elif ! grep -q "test_conflicting_aliases_during_combine" "$TMP_ROOT/verify_baseline.log" || ! grep -q "AssertionError" "$TMP_ROOT/verify_baseline.log"; then
    echo "Error: baseline test failed without expected test_conflicting_aliases_during_combine AssertionError. See $TMP_ROOT/verify_baseline.log" >&2
    cat "$TMP_ROOT/verify_baseline.log" >&2 || true
    exit 1
  else
    echo "[Dry-Run] Confirmed baseline official SWE-bench test reproduces AssertionError (FAIL before fix)."
  fi
  build_agent_cmd "l0"
  echo "[Dry-Run] Agent command (${#CMD_ARGS[@]} args): ${CMD_ARGS[*]:0:8} ... <identical-prompt>"
  echo "================================================================="
  exit 0
fi

warn_bare_contamination() {
  if [ "$AGENT" = "codex" ] && [ -f "${CODEX_HOME:-$HOME/.codex}/config.toml" ] && grep -q "inboost" "${CODEX_HOME:-$HOME/.codex}/config.toml" 2>/dev/null; then
    echo "[Warn] Global Codex config registers inboost-longrun; the 'bare' arm may still see L0 tools. Set CODEX_HOME to a clean profile for a strict comparison." >&2
  fi
  if [ "$AGENT" = "claude" ] && [ -f "$HOME/.claude/rules/inboost_longrun.md" ]; then
    echo "[Warn] Global ~/.claude/rules/inboost_longrun.md is loaded in every session; the 'bare' arm will receive L0 guidance. Move it aside for a strict comparison." >&2
  fi
}

if [ "$MODE" = "compare" ]; then
  warn_bare_contamination
  run_one_arm "bare"
  run_one_arm "l0"
elif [ "$MODE" = "bare" ]; then
  warn_bare_contamination
  run_one_arm "bare"
else
  run_one_arm "$MODE"
fi

echo ""
echo "================================================================="
echo " Summary ($INSTANCE_ID)"
echo "================================================================="
python3 - "$TMP_ROOT" "$MODE" <<'PY'
import json, pathlib, sys
root = pathlib.Path(sys.argv[1])
mode = sys.argv[2]
arms = ["bare", "l0"] if mode == "compare" else [mode]
rows = [json.loads((root / f"metrics_{a}.json").read_text()) for a in arms]
print("Note: 'Cmds' counts shell executions (Codex command_execution / Claude Bash tool uses); 'l0 (MCP+rules)' includes both MCP tools and project rules.")
print(f"{'Arm':15s} | {'Result':6s} | {'Wall':7s} | {'Cmds':4s} | {'MCP':4s} | {'Non-Cached In':13s} | {'Output':7s} | {'Patch':7s}")
print("-" * 83)
for r in rows:
    nc_in = f"{r['nc_in']:,d}" if r["nc_in"] is not None else "n/a"
    out = f"{r['out']:,d}" if r["out"] is not None else "n/a"
    label = r.get("label", r["arm"])
    print(f"{label:15s} | {r['verdict']:6s} | {r['wall']:6.1f}s | {r['cmds']:4d} | {r['mcp_total']:4d} | {nc_in:>13s} | {out:>7s} | {r['patch_bytes']:6d}B")
    if r["mcp_tools"]:
        print(f"  MCP tools: {r['mcp_tools']}")
if mode != "compare" and rows and rows[0]["verdict"] != "PASS":
    sys.exit(1)
PY
echo "================================================================="
