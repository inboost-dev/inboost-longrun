---
name: verify-syntax-locally
description: Run fast local syntax validation on modified files (.py, .go, .rs, .json, .js) before finishing edits using l0_verify_syntax or inboost-longrun check.
license: MIT
category: quality
tags: [syntax-check, pre-commit, python, go, rust, javascript, mcp]
---

# Verify Syntax Locally

Catch syntax errors locally on CPU before finishing edits or running expensive test suites.

## 1. Check Required Local Binary

Verify that `inboost-longrun` is installed and available:

```bash
command -v inboost-longrun && inboost-longrun version
```

If `inboost-longrun` is not installed yet, download the verified Community Edition archive from GitHub Releases. Note that installing this skill **does not** automatically install binaries or modify IDE settings.

## 2. Workflow

1. **Validate immediately after editing** via the `l0_verify_syntax` MCP tool or `inboost-longrun check <file_path>`.
2. **Check all modified and untracked code files** before finishing with `inboost-longrun check --changed .` (or `--base <ref>` in CI/PRs).
3. **Fix any reported syntax issue** before invoking `l0_run_test` or `inboost-longrun run`.
