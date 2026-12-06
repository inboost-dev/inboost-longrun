---
name: inspect-code-without-full-file-reads
description: Inspect module structure, probe environment/runners, search symbols, and read bounded code slices without dumping entire files into context.
license: MIT
category: code-navigation
tags: [code-outline, symbol-search, targeted-code-reads, signature-outline, context-conservation, mcp]
---

# Inspect Code Without Full-File Reads

Use environment probing, scoped symbol search, structural outlines, and bounded line-range reads instead of loading entire large files into the LLM context window.

## 1. Check Required Local Binary

Before invoking L0 tools, verify that `inboost-longrun` is installed and available:

```bash
command -v inboost-longrun && inboost-longrun version
```

If `inboost-longrun` is not installed yet, download the verified Community Edition archive from GitHub Releases (or run `./install.sh --dry-run` from the unpacked release) before continuing. Note that installing this skill **does not** automatically install binaries or change IDE settings.

## 2. Workflow

1. **Probe workspace runners once** via `l0_env_probe` (or `inboost-longrun env`) instead of running `ls /opt` or `which` chains.
2. **Search symbols cleanly** via `l0_search_symbols` (or `inboost-longrun search <query> [dir]`), which skips `.git`, `node_modules`, `.venv`, and binary files.
3. **Inspect file structure** via `l0_view_outline` (or `inboost-longrun outline <file>`) to get class/function signatures with 1-based line numbers (Go/Python AST outlines include exact `[Lstart-Lend]` ranges; other languages use a brace-aware structural scan).
4. **Read only the relevant range** via `l0_read_slice` (or `inboost-longrun read <file> --symbol <name>` / `--start N --end M`) instead of full-file `cat`.
5. **Verify syntax** after editing with `l0_verify_syntax` or `inboost-longrun check --changed .`.
