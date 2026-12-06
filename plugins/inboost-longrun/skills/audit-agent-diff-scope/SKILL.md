---
name: audit-agent-diff-scope
description: Audit agent git diffs for scope containment, syntax integrity, and token savings before committing or opening a PR.
license: MIT
category: code-review
tags: [diff-audit, scope-guard, code-review, ci, git-diff, mcp]
---

# Audit Agent Diff Scope

Verify that an agent's working tree changes stay focused and syntactically valid before committing or opening a pull request.

## 1. Check Required Local Binary

Verify that `inboost-longrun` is installed before running L0 scope checks:

```bash
command -v inboost-longrun && inboost-longrun version
```

If missing, install the Community Edition binary from GitHub Releases (`README.md`). Installing this skill alone **does not** modify your IDE settings.

## 2. Workflow

1. **Check diff scope & hygiene** via `l0_verify_edit_scope` (MCP) or `inboost-longrun scope .` (CLI) to verify modified lines (including untracked files) stay within the surgical budget (`<= 180` lines default) and review advisory hygiene warnings (unsolicited diagrams/Mermaid/ASCII-art, new Markdown or image files, decorative emojis in code, leftover breakpoints, wholesale rewrites).
2. **Verify syntax on changed files** via `l0_verify_syntax` (MCP) or `inboost-longrun check --changed .` (CLI).
3. **Review session savings** with the `l0_savings_report` MCP tool (MCP sessions only).
4. **Commit following the target repository's contribution rules** (e.g. Conventional Commits, `git commit -s` only if the project requires sign-off) once all checks pass.
