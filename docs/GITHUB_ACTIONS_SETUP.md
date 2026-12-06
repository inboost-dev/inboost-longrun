# InBoost LongRun Community — Setup Guide for GitHub Actions

Add `inboost-longrun` to any GitHub Actions workflow in 3 lines using the official composite action ([action.yml](https://github.com/inboost-dev/inboost-longrun/blob/main/action.yml)).

## 1. Quickstart Workflow

Copy [inboost-ci.yml](https://github.com/inboost-dev/inboost-longrun/blob/main/examples/github-actions/inboost-ci.yml) into `.github/workflows/inboost-ci.yml`:

```yaml
- uses: actions/checkout@v4
  with:
    fetch-depth: 0
    persist-credentials: false

- name: Install InBoost LongRun Community
  uses: inboost-dev/inboost-longrun@v1.0.0
  with:
    version: v1.0.0

- name: Run tests with crushed tracebacks
  run: inboost-longrun run pytest -q --force-full-suite

- name: Verify PR diff scope & syntax
  env:
    BASE_BRANCH: ${{ github.base_ref }}
    BEFORE_SHA: ${{ github.event.before }}
  run: |
    if [ -n "$BASE_BRANCH" ]; then
      BASE_REF="origin/${BASE_BRANCH}"
    elif [ -n "$BEFORE_SHA" ] && [ "$BEFORE_SHA" != "0000000000000000000000000000000000000000" ] && git rev-parse --verify "$BEFORE_SHA" >/dev/null 2>&1; then
      BASE_REF="$BEFORE_SHA"
    elif git rev-parse --verify HEAD~1 >/dev/null 2>&1; then
      BASE_REF="HEAD~1"
    else
      BASE_REF=""
    fi
    if [ -n "$BASE_REF" ]; then
      inboost-longrun scope . --base "$BASE_REF"
      inboost-longrun check --changed . --base "$BASE_REF" --strict
    else
      inboost-longrun scope .
      inboost-longrun check --changed . --strict
    fi
```

## 2. Optional Inputs

| Input | Default | Description |
| :--- | :--- | :--- |
| `version` | `latest` | Release tag (e.g. `v1.0.0`) or `latest` |
| `repository` | `inboost-dev/inboost-longrun` | Source GitHub repository for releases |
| `token` | `''` | Optional GitHub token when downloading from a private repository |
| `run-audit` | `'false'` | Automatically run `scope` and `check --changed` to `$GITHUB_STEP_SUMMARY` |
| `base-ref` | `''` | Base git ref for PR/push diffs (auto-detects `origin/<base_ref>` or `HEAD~1`) |
| `max-lines` | `'180'` | Maximum modified lines allowed when `run-audit` is enabled |
| `strict` | `'false'` | Fail when syntax checks are skipped because a language checker is missing or unsupported |
| `install-dir` | `${{ runner.temp }}/inboost-longrun` | Custom installation directory |

## 3. Security Guarantees

- **Strict SHA256 Verification**: Downloads both the release tarball and `SHA256SUMS` over HTTPS (`--proto '=https' --tlsv1.2`), verifying the archive hash before extraction (`sha256sum -c` / `shasum -a 256 -c`). For maximum supply-chain assurance, pin an explicit `version` tag and optionally verify Sigstore provenance via `gh attestation verify`.
- **Offline Binary**: After download, `inboost-longrun` makes zero network calls and emits zero telemetry.
- **Secret Handling**: `l0_verify_syntax` and file-inspection tools never read `.env*`, keystores, or credential files; `l0_verify_edit_scope` skips untracked sensitive files before reading and excludes tracked sensitive paths from diff analysis without echoing secret contents. Note that `inboost-longrun run` / `l0_run_test` executes your workflow's test command in the runner shell with the runner's environment.

## 4. GitHub Copilot Coding Agent

To enable `inboost-longrun` inside GitHub Copilot Coding Agent environments:

1. Create `.github/workflows/copilot-setup-steps.yml` in your repository to pre-install the verified binary:
   ```yaml
   jobs:
     copilot-setup-steps:
       runs-on: ubuntu-latest
       steps:
         - uses: inboost-dev/inboost-longrun@v1.0.0
           with:
             version: v1.0.0
   ```
2. Add the restricted `--read-only` MCP server under **Repository Settings → Copilot → Coding agent → MCP configuration** (recommended because Copilot invokes configured tools autonomously without per-call approval; all 8 exposed tools advertise `annotations.readOnlyHint: true`):
   ```json
   {
     "mcpServers": {
       "inboost-longrun": {
         "type": "local",
         "command": "inboost-longrun",
         "args": ["--read-only"],
         "tools": [
           "l0_env_probe",
           "l0_search_symbols",
           "l0_view_outline",
           "l0_read_slice",
           "l0_clean_test_log",
           "l0_verify_syntax",
           "l0_verify_edit_scope",
           "l0_savings_report"
         ]
       }
     }
   }
   ```
3. Verify in a live Copilot session after enabling that the server starts and tools are discovered as expected.

## 5. Skills.sh Discovery for AI Coding Agents

Repositories can also install the `inboost-longrun` agent skills directly via Vercel Labs `skills.sh`:

```bash
npx skills add inboost-dev/inboost-longrun
```
