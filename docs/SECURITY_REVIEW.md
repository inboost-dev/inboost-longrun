# AppSec & Engineering Manager Review (`inboost-longrun`)

This one-page summary covers the security, provenance, and licensing posture of **InBoost LongRun Community Edition** for team leads and AppSec reviewers.

---

## 1. Binary & Dependency Provenance
- **Zero External Dependencies:** `go.mod` uses the Go standard library only (zero third-party Go modules, zero transitive supply-chain tree; minimum language version `1.22`, official releases compiled with the latest supported stable Go toolchain and scanned with `govulncheck`).
- **Static Compilation:** Built with `CGO_ENABLED=0` and `-trimpath`, producing a single `~3.0 MB` binary with zero `libc` or dynamic-library dependencies.
- **Self-Verifiable Artifacts:**
  - Verify release archive integrity before extraction: `sha256sum -c SHA256SUMS --ignore-missing` (Linux) or `grep <archive> SHA256SUMS | shasum -a 256 -c -` (macOS)
  - Verify static linking on Linux: `ldd $(which inboost-longrun)`
  - Audit binary strings / tree cleanliness (from source): `make audit-clean`

## 2. Data, Network & Secret Isolation
- **Zero Telemetry & Zero Binary Network Calls:** The Go binary imports zero `net`/`net/http`/`crypto/tls` packages and collects zero telemetry, analytics, or crash reports. Note that this offline guarantee applies to the `inboost-longrun` binary itself: when `l0_run_test` is used, child test commands run in the caller's shell environment and inherit the caller's network/environment permissions.
- **Optional Read-Only MCP Mode (`--read-only` / `INBOOST_DISABLE_RUN_TEST=1`):** Teams that only want AST outlines, log crushing, syntax checks, and diff scope verification without shell command execution can launch the MCP server with `--read-only` (or `INBOOST_DISABLE_RUN_TEST=1`), which removes `l0_run_test` from both `tools/list` and `tools/call`. Example deployment via installer or static `.mcp.json`:
  ```bash
  ./install.sh --ide claude --read-only --project /path/to/repo
  ```
  ```json
  {
    "mcpServers": {
      "inboost-longrun": {
        "command": "/usr/local/bin/inboost-longrun",
        "args": ["--read-only"]
      }
    }
  }
  ```
- **Data Flow Boundary:**
  ```text
  Workspace files ──(denylist + bounded slices)──▶ inboost-longrun (local stdio MCP, 0 network)
        │                                                   │
        ▼                                                   ▼
  IDE / Agent Client (governed by your model/retention) ◀───┘
        │
        └──(CI only: action.yml)──▶ GitHub Actions job log & $GITHUB_STEP_SUMMARY
  ```
- **Secret-Path Guard (Symlink-Safe Denylist):** Canonicalizes paths (resolving symlinks and relative segments) and blocks `.env*`, SSH keys, `.aws`, `.kube`, `.docker`, `.azure`, `.gcloud`, `.config/gh`, `.codex/auth.json`, `.claude/.credentials.json`, `.npmrc`, `.pypirc`, `.netrc`, `.git-credentials`, `credentials*.json`, `secrets.*`, `/proc/*`, `/sys/*`, and key/keystore/state files across file-reading, search, outline, syntax, and log-cleaning entrypoints. (Note: this is a path-based denylist, not an OS filesystem sandbox; `l0_run_test` executes caller-supplied commands with the caller's environment.)
- **Deterministic Local Execution:** Log compression, Go AST parsing & Go syntax checks (`go/parser`), brace-aware outlining, and diff-scope analysis run in-process (using hardened `git` diff retrieval in 0-arg mode); Python AST outlining and syntax checks invoke `python3 -I -S` (isolated mode, zero `sys.path[0]` CWD imports); Rust checks invoke `rustfmt --emit stdout --edition <ed>`; JS checks invoke `node --check` using a private `0700` temp directory (`os.MkdirTemp`) cleaned immediately on return.
- **Zero Hooks:** Does not install `PreToolUse` or `Stop` hooks or wrap shell commands.

## 3. Safe Installer Guarantees
- **User-Space Installation:** `install.sh` installs into `~/.local/bin` by default (no `sudo` or root access, no `curl | bash` required).
- **Zero `skills/` Mutation:** Never reads, overwrites, or deletes user or IDE `skills/` directories.
- **Non-Destructive Cleanup:** `--uninstall` creates timestamped `.bak.<timestamp>` backups before cleaning any legacy entries, and safely skips malformed JSON without overwriting.
- **Clean Preview & Removal:** Supports `--dry-run`, `--no-mcp`, `--no-rules`, and `--uninstall`.
- **Zero Silent Post-Install Execution:** `npm` (`@inboost/longrun` template) packaging contains zero `postinstall` hooks. Note: `action.yml` and devcontainer feature scripts download release archives from GitHub over TLS (`--proto '=https' --tlsv1.2`) and verify `SHA256SUMS`.
- **Codex Trust Compliance:** Never writes `--dangerously-bypass-hook-trust` or `--dangerously-bypass-approvals-and-sandbox` into user configurations.

## 4. License Summary for Legal & Procurement
- **Runtime, MCP Server & Binaries:** Source-available under **BSL 1.1** ([LICENSE](../LICENSE)), automatically converting to **MIT** on **`2029-12-06`** (three years from `v1.0.0` release). See [NOTICE](../NOTICE) for component boundaries and the MIT Change License text, and [GO_LICENSE](../GO_LICENSE) for the Go standard library/runtime BSD-3-Clause notice included in all release archives.
  - **Free for Internal & CI Use:** Individual developers, company engineering teams, Affiliates, and authorized contractors working on internal repositories, testing, debugging, and CI/CD pipelines may use `inboost-longrun` free of charge, and external IDE plugins may invoke a separately user-installed binary.
  - **Restrictions:** Prior to `2029-12-06`, production use does not permit, without a commercial license (`inbound@inboost.pro`): (a) providing a hosted, managed, cloud, multi-tenant, or commercial SaaS, API, or inference-proxy service to third parties; or (b) bundling, embedding, wrapping, white-labeling, or reselling `inboost-longrun` as part of a commercial product, paid IDE plugin/extension, or competing developer tool or agentic coding service.
- **Skills & Demos:** Standalone skills (`skills/`) and reproducible demos (`examples/demo/`) are licensed under **MIT** (`skills/LICENSE`, `examples/demo/LICENSE`).
