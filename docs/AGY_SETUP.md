# Google Antigravity (`agy`) Setup

> [!NOTE]
> **Additional setup steps may be required for `agy`:** depending on your Antigravity CLI/IDE version, you may need to copy the CLI guidance file into `.agents/rules/` manually or add the MCP server entry directly in your Antigravity MCP configuration.

### 1. Install
```bash
npm install -g inboost-longrun   # or: pip install inboost-longrun (or GitHub Releases binary in PATH)
```

### 2. Register MCP
```bash
agy mcp add inboost-longrun inboost-longrun
```
If `agy mcp add` is unavailable or uses a different syntax in your version, copy the server block from [antigravity.mcp.json](../examples/mcp/antigravity.mcp.json) into your Antigravity MCP settings (add `"--read-only"` to `args` to disable `l0_run_test`).

### 3. Add CLI Rules (Recommended for `agy`)
```bash
./install.sh --ide antigravity --project /path/to/repo
# Or manually:
mkdir -p .agents/rules && cp inboost_rules_cli.md .agents/rules/inboost_longrun.md
```

### Verify & Remove
- Verify: `inboost-longrun version`
- Remove: `agy mcp remove inboost-longrun` (and delete `.agents/rules/inboost_longrun.md`)
