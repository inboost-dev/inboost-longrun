---
name: compress-verbose-test-failures
description: Compress verbose test failure logs and stack traces (pytest, unittest, go test, cargo test) into concise failing assertions and user stack frames.
license: MIT
category: testing
tags: [test-logs, traceback-compression, pytest, go-test, ci, debugging, mcp]
---

# Compress Verbose Test Failures

Filter noisy test runner output locally on CPU so the agent sees only failing test names, assertions, and user stack frames instead of hundreds of lines of setup/fixture noise.

## 1. Check Required Local Binary

Verify that `inboost-longrun` is installed before running L0 test commands:

```bash
command -v inboost-longrun && inboost-longrun version
```

If missing, install the Community Edition binary from GitHub Releases (`README.md`). Installing this skill alone **does not** modify your IDE settings.

## 2. Workflow

1. **Run tests through L0** instead of raw test commands:
   - CLI / CI: `inboost-longrun run pytest -q tests/test_target.py`
   - MCP: invoke `l0_run_test` with `command` and `cwd`.
2. **Clean existing raw logs** if needed via `l0_clean_test_log` or `inboost-longrun clean <log_file>` (or pipe stdin).
3. **Verify diff scope and syntax** before finishing via `l0_verify_edit_scope` (`inboost-longrun scope .`) and `l0_verify_syntax` (`inboost-longrun check --changed`).
