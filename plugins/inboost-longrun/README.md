# InBoost LongRun Plugin for Claude Code

Bundles:
- **5 MIT Task Skills**: `probe-workspace-environment`, `inspect-code-without-full-file-reads`, `compress-verbose-test-failures`, `verify-syntax-locally`, and `audit-agent-diff-scope`.
- **9-Tool Passive Local MCP Server** (`.mcp.json`): `l0_env_probe`, `l0_search_symbols`, `l0_view_outline`, `l0_read_slice`, `l0_clean_test_log`, `l0_verify_syntax`, `l0_verify_edit_scope`, `l0_run_test`, `l0_savings_report`.
- **Zero Hooks**: Pure on-demand L0 tools without `PreToolUse` or `Stop` interception.

## Prerequisite

Install the `inboost-longrun` binary in your `PATH` (e.g. `~/.local/bin/inboost-longrun`) from GitHub Releases.

## Verify & Disable

- Verify binary: `inboost-longrun version`
- Disable or remove anytime: `/plugin uninstall inboost-longrun@inboost-longrun` (or `./install.sh --uninstall`).
