# InBoost LongRun Community Edition

> AI Agent Development Tools

Coding agents like Claude Code and Codex are smart engineers working bare-handed. They scroll through thousand-line test dumps, read whole files to find one function, and burn turns fixing syntax errors or runaway diffs.

InBoost LongRun gives them a local toolkit: a single offline Go binary (`CGO_ENABLED=0`) with 9 passive MCP tools and a matching CLI. It compresses failing test logs on your CPU, builds Go and Python AST outlines with `[Lstart-Lend]` line ranges, and checks syntax and diff scope locally before the next turn. It installs no hooks and sends no telemetry.

It is free for internal work repositories, teams, and CI/CD under BSL 1.1 ([LICENSE](LICENSE), converting to MIT on `2029-12-06`; standalone skills and demos are MIT, see [NOTICE](NOTICE)).

## Quick start

### 1. Install

```bash
# npm (or run directly with `npx inboost-longrun`)
npm install -g inboost-longrun

# or pip
pip install inboost-longrun

# or Homebrew (macOS & Linux)
brew install inboost-dev/tap/inboost-longrun
```

<details>
<summary>Direct GitHub Releases binary (SHA256-verified), Windows, or <code>go install</code></summary>

```bash
# Pick the archive for your OS and architecture:
#   Linux x86_64: inboost-longrun-community-linux-x86_64.tar.gz
#   Linux arm64:  inboost-longrun-community-linux-arm64.tar.gz
#   macOS:        inboost-longrun-community-macos.tar.gz (verify with `shasum -a 256 -c -`)
mkdir -p /tmp/inboost-longrun-dist && cd /tmp/inboost-longrun-dist
ARCHIVE="inboost-longrun-community-linux-x86_64.tar.gz"
curl --proto '=https' --tlsv1.2 -fsSLO "https://github.com/inboost-dev/inboost-longrun/releases/download/v1.0.0/${ARCHIVE}"
curl --proto '=https' --tlsv1.2 -fsSLO https://github.com/inboost-dev/inboost-longrun/releases/download/v1.0.0/SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing
tar -xzf "${ARCHIVE}"
./install.sh
export PATH="$HOME/.local/bin:$PATH"
```

```powershell
# Windows PowerShell:
$dir = "$env:LOCALAPPDATA\inboost-longrun"; New-Item -ItemType Directory -Force $dir | Out-Null
$zip = "$dir\inboost-longrun-community-windows-x86_64.zip"
Invoke-WebRequest "https://github.com/inboost-dev/inboost-longrun/releases/download/v1.0.0/inboost-longrun-community-windows-x86_64.zip" -OutFile $zip
Invoke-WebRequest "https://github.com/inboost-dev/inboost-longrun/releases/download/v1.0.0/SHA256SUMS" -OutFile "$dir\SHA256SUMS"
$expected = (Select-String -Path "$dir\SHA256SUMS" -Pattern "inboost-longrun-community-windows-x86_64\.zip$").Line.Split(" ", [StringSplitOptions]::RemoveEmptyEntries)[0].ToLower()
$actual = (Get-FileHash $zip -Algorithm SHA256).Hash.ToLower()
if ($actual -ne $expected) { throw "SHA256 mismatch: expected $expected, got $actual" }
Expand-Archive $zip -DestinationPath $dir -Force
[Environment]::SetEnvironmentVariable("Path", "$dir;" + [Environment]::GetEnvironmentVariable("Path", "User"), "User")
```

```bash
# Build from source (Go 1.22+):
go install github.com/inboost-dev/inboost-longrun@v1.0.0
```
</details>

### 2. Connect to Claude Code or Codex

```bash
# Claude Code (registers across all projects)
claude mcp add --transport stdio --scope user inboost-longrun -- inboost-longrun

# OpenAI Codex CLI (saved globally in ~/.codex/config.toml)
codex mcp add inboost-longrun -- inboost-longrun
```

If you want to disable shell test execution (`l0_run_test`) in MCP, append `--read-only` to the command above.

Google Antigravity (`agy`) is supported, though it may require extra setup steps (registering MCP manually or copying CLI rules). See [docs/AGY_SETUP.md](docs/AGY_SETUP.md).

For optional project rules, run `./install.sh --ide claude --project /path/to/repo` (or `--ide codex`) from an extracted release archive or git clone. Claude Code users can also install the bundled plugin with `/plugin marketplace add inboost-dev/inboost-longrun` followed by `/plugin install inboost-longrun@inboost-longrun` (it includes MCP and 5 MIT skills, so skip the `claude mcp add` step above if you use it), or add standalone MIT skills with `npx skills add inboost-dev/inboost-longrun`. VS Code / GitHub Copilot (`.vscode/mcp.json` and Copilot Coding Agent), Cursor, and GitHub Actions configs live in [examples/mcp/README.md](examples/mcp/README.md) and [docs/GITHUB_ACTIONS_SETUP.md](docs/GITHUB_ACTIONS_SETUP.md).

### 3. Check the installation

```bash
inboost-longrun version && inboost-longrun env .
```

You can also verify MCP registration with `claude mcp list` or `codex mcp list` (pass `--allowedTools "mcp__inboost-longrun__*"` for headless `claude -p` runs).

## The 9 tools

| MCP tool | CLI | What it does |
| :--- | :--- | :--- |
| `l0_env_probe` | `inboost-longrun env` | Workspace manifests, git branch, virtualenvs, test runners |
| `l0_search_symbols` | `inboost-longrun search` | Scoped symbol and text search (skips `.git`, `node_modules`, `.venv`, binaries) |
| `l0_view_outline` | `inboost-longrun outline` | Go and Python AST outlines and structural scans with `[Lstart-Lend]` ranges |
| `l0_read_slice` | `inboost-longrun read` | Bounded line-range or symbol slice reader (max 300 lines) |
| `l0_clean_test_log` | `inboost-longrun clean` | Compresses pytest, unittest, Go, Rust, JS, and Docker failure logs |
| `l0_run_test` | `inboost-longrun run` | Timeboxed local test runs with crushed failure summaries |
| `l0_verify_syntax` | `inboost-longrun check` | Local syntax validation (`.py`, `.go`, `.rs`, `.json`/JSONC, `.js`/`.mjs`/`.cjs`) |
| `l0_verify_edit_scope` | `inboost-longrun scope` | `git diff` budget (`<= 180` lines) and hygiene warnings |
| `l0_savings_report` | `inboost-longrun report` | Session raw-output reduction scorecard (MCP session) |

The Go binary makes no network calls, collects no telemetry, installs no `PreToolUse` or `Stop` hooks, and blocks `.env*`, SSH/cloud keys, and credential paths via a symlink-safe denylist. Details are in [docs/SECURITY_REVIEW.md](docs/SECURITY_REVIEW.md).

## Benchmarks and contributions

All numbers in this repo are reproducible on your own machine:

```bash
git clone --branch v1.0.0 --depth 1 https://github.com/inboost-dev/inboost-longrun.git && cd inboost-longrun
./examples/demo/run_demo.sh
```

The offline demo takes about a second with no API key. It compresses a 194-line failing `unittest` log (18,267 bytes) down to 27 lines (1,478 bytes) while keeping the failing test, user frame, and `ZeroDivisionError`, and reduces a 127-line Python module (4,802 bytes) to a 31-line AST outline (2,036 bytes).

If you want to test real agent runs side by side on a pinned SWE-bench Verified bug (`django__django-15128`), run `./examples/demo/run_sample.sh --compare` with your own Claude Code or Codex CLI (see [docs/BENCHMARKS.md](docs/BENCHMARKS.md)).

We would love your real-world numbers and additions. Run the benchmark on your own repositories or models and share the results in an issue or discussion. Pull requests are welcome for new test-runner failure parsers, language syntax checkers, AST outline improvements, and IDE recipes. See [CONTRIBUTING.md](CONTRIBUTING.md) (bug reports and benchmark discussions do not require signing the CLA; code PRs use `git commit -s` under [CLA.md](CLA.md)).

## Licensing

Developers, open-source maintainers, engineering teams, Affiliates, and contractors can use `inboost-longrun` free for internal development, testing, and CI/CD under the BSL 1.1 Additional Use Grant ([LICENSE](LICENSE)). IDE plugins may use `inboost-longrun` only as a separately user-installed copy, or under a commercial license. Prior to `2029-12-06` (when `v1.0.0` converts to MIT), a commercial license (`inbound@inboost.pro`) is required to bundle, embed, or resell `inboost-longrun` in a commercial product or IDE plugin, or to offer a hosted multi-tenant SaaS/API service powered by it.

## Uninstall and docs

```bash
claude mcp remove --scope user inboost-longrun   # or: codex mcp remove inboost-longrun
rm -f ~/.local/bin/inboost-longrun             # or from archive/clone: ./install.sh --uninstall --project /path/to/repo
```

[Antigravity (`agy`)](docs/AGY_SETUP.md) | [MCP configs](examples/mcp/README.md) | [GitHub Actions & Copilot](docs/GITHUB_ACTIONS_SETUP.md) | [Benchmarks](docs/BENCHMARKS.md) | [Security review](docs/SECURITY_REVIEW.md) | [SECURITY.md](SECURITY.md) | [NOTICE](NOTICE) | [GO_LICENSE](GO_LICENSE)

Build from source (Go 1.22+): `make all` | `make release` | `make packages`
