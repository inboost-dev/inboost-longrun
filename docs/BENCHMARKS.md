# Benchmarks & Reproducible Verification (`inboost-longrun` Community Edition)

All benchmarks in this repository are **100% locally reproducible** and verified against deterministic CPU outputs or official test suites.

---

## 1. Why 9-Tool Passive L0 (Zero Hooks)

`inboost-longrun` is a passive on-demand MCP server and CLI (`CGO_ENABLED=0` Go stdlib):
- **Zero shell hooks & no native read caps:** No `PreToolUse` or `Stop` wrappers, no forced lifecycle stages, and no hooks capping native IDE file reads.
- **Native exploration preserved:** Agents continue using `rg`/`sed`/native file reads for normal search and edits, calling `inboost-longrun` only at high-ROI points:
  1. `l0_env_probe` (`env`) — single-call workspace manifests, git branch, virtualenvs, and test runners.
  2. `l0_run_test` (`run`) / `l0_clean_test_log` (`clean`) — timeboxed test execution with local CPU failure compression.
  3. `l0_verify_syntax` (`check --changed`) & `l0_verify_edit_scope` (`scope`) — 0-arg multi-file syntax check and `git diff` budget & hygiene audit.
  4. On-demand `l0_view_outline` (`outline`), `l0_read_slice` (`read`), `l0_search_symbols` (`search`), and `l0_savings_report` (MCP session scorecard).

---

## 2. Reproducible Local CPU Micro-Benchmark (`./examples/demo/run_demo.sh`)

Run `./examples/demo/run_demo.sh` locally (0 network calls, 0 API keys, ~1 second) to observe exact before/after outputs on the included fixtures (`examples/demo/sample_service.py` and `examples/demo/test_sample_service.py`):

| Benchmark Stage | Raw / Full Output | With `inboost-longrun` L0 | Measured Reduction |
| :--- | :--- | :--- | :--- |
| **Verbose `unittest` failure** (`run` / Test Crusher) | `194 lines (~18.3 KB)` | **`27 lines (~1.6 KB)`** | **`-86.1%` lines, `-91.4%` bytes** *(varies slightly by checkout path & Python 3.11+ carets)* |
| **Module AST outline** (`l0_view_outline`) | `127 lines (4,802 bytes)` | **`31 lines (2,036 bytes)`** | **`-75.6%` lines, `-57.6%` bytes** (`[Lstart-Lend]` ranges) |

The demo executes four deterministic steps:
1. `inboost-longrun env` — compact stack-aware environment probe.
2. `inboost-longrun search` + `read --symbol` — scoped symbol lookup and bounded slice read.
3. `l0_view_outline` via JSON-RPC — Python AST class/method outline with exact `[Lstart-Lend]` line ranges without reading full file bodies.
4. `inboost-longrun run` — compresses 194 lines of noisy verbose-logging `unittest` fixture output into 27 lines while preserving the exact `ERROR` header, `ZeroDivisionError` traceback, and user stack frames (while `./examples/demo/run_sample.sh` tests a real SWE-bench Verified Django bug).

---

## 3. Reproducible Live SWE-bench Verified Sample (`./examples/demo/run_sample.sh`)

To test real agent behavior end-to-end (~1 minute) on an official SWE-bench Verified bug (**`django__django-15128`**, `django/django` @ `cb383753`, `Query.change_aliases raises an AssertionError`; requires Python `3.9–3.12` and clones `django/django` + installs `asgiref`/`sqlparse` unless `--repo-cache` + preinstalled deps are provided), run with your own **Codex CLI** or **Claude Code CLI**:

```bash
# Preview workspace setup & confirm the baseline official test fails before any fix:
./examples/demo/run_sample.sh --dry-run

# Run with InBoost L0 (rules delivered via AGENTS.md / .claude/rules/, identical user prompt):
./examples/demo/run_sample.sh

# Fair side-by-side comparison (Bare vs InBoost L0, byte-for-byte identical user prompt):
./examples/demo/run_sample.sh --compare
```

The runner checks out the exact base commit in `/tmp`, keeps `bare` and `l0` user prompts identical, verifies both patches against the official regression test (`test_conflicting_aliases_during_combine`), and prints a side-by-side table (Pass/Fail, Wall Time, Shell Commands, MCP Calls, Non-Cached Input, Output, and Patch Size).

---

## 4. Multi-Task Cohort Benchmark Policy

Full multi-task SWE-bench Verified cohort scorecards (`N >= 50`) are published here only when backed by clean, non-seeded, Docker-verified runs on publicly available models.
