# Copy-Paste MCP Configurations (`inboost-longrun`)

All configurations launch the 100% offline **9-tool passive L0 MCP server** over `stdio` with **zero hooks**:

- **Claude Code** (`.mcp.json` at project root): [claude_code.mcp.json](claude_code.mcp.json)
- **OpenAI Codex CLI** (`~/.codex/config.toml`): [codex.config.toml](codex.config.toml)
- **VS Code / GitHub Copilot** (`.vscode/mcp.json`): [vscode_copilot.mcp.json](vscode_copilot.mcp.json)
- **Cursor** (`.cursor/mcp.json`): [cursor.mcp.json](cursor.mcp.json)
- **Google Antigravity (`agy`)** (`agy mcp add inboost-longrun inboost-longrun`): [antigravity.mcp.json](antigravity.mcp.json)

Or run `./install.sh --ide <claude|codex|antigravity|all> --project /path/to/repo` from a release archive.

To disable shell test execution (`l0_run_test`), set `"args": ["--read-only"]` (and use the absolute path to `inboost-longrun` if `~/.local/bin` is not in your GUI IDE `PATH`).
