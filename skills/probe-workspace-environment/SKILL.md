---
name: probe-workspace-environment
description: Probe workspace manifests, git branch, virtualenvs, and available test runners in one offline call using l0_env_probe and l0_search_symbols.
license: MIT
category: discovery
tags: [env-probe, symbol-search, test-runners, manifests, context-conservation, mcp]
---

# Probe Workspace Environment

Replace repeated `ls /opt`, `which`, and unbounded `find` commands with one deterministic local probe and scoped symbol search.

## 1. Check Required Local Binary

Verify that `inboost-longrun` is installed and available:

```bash
command -v inboost-longrun && inboost-longrun version
```

If missing, install the Community Edition binary from GitHub Releases (`README.md`). Installing this skill alone **does not** modify your IDE settings.

## 2. Workflow

1. **Probe once at task start** via `l0_env_probe` (or `inboost-longrun env .`) to get OS/CPU, git branch, project manifests (`pyproject.toml`, `go.mod`, `Cargo.toml`, `package.json`), local `.venv`, available runtimes, and the suggested test runner.
2. **Search code safely** via `l0_search_symbols` (or `inboost-longrun search <query> [dir] --glob '*.py'`), which automatically skips `.git`, `node_modules`, `dist`, `target`, `.venv`, `.env`, and binary files.
3. **Inspect structure and read slices** with `l0_view_outline` and `l0_read_slice` before making edits.
