# Agent & Engineering Guidelines (`inboost-longrun`)

## 1. Repository Scope & License
- Standalone **InBoost LongRun Community Edition** (BSL 1.1, converting to MIT on 2029-12-06).
- Zero network calls, zero telemetry, zero external runtime dependencies (`CGO_ENABLED=0` Go stdlib only).
- Pure lightweight 9-tool passive L0 MCP server & CLI (zero hooks, zero lifecycle ceremony).
- All code, docs, and commits must stay strictly in English and free of proprietary/commercial extensions.

## 2. Verification & Build Rules
Before committing or releasing any change:
1. Format & static check: `gofmt -l .` (must be empty) and `go vet ./...`.
2. Unit tests: `go test -v ./...`.
3. Cleanliness audit: `make audit-clean`.
4. Full release build & checksum verification: `make release && (cd dist && sha256sum -c SHA256SUMS)`.

## 3. Installer & Security Rules
- Never touch IDE `skills/` directories.
- Never overwrite user JSON configs blindly: always parse, clean only `inboost-longrun` entries, and create `.bak.<timestamp>` backups.
- Never enable `--dangerously-bypass-hook-trust` or `--dangerously-bypass-approvals-and-sandbox` in user configurations.
- Never read `.env` or secret files into process logs or outputs.

## 4. Git & Contribution Hygiene
- Sign off all commits (`git commit -s`) under [CLA.md](CLA.md).
- Use Conventional Commits (`feat(...)`, `fix(...)`, `docs(...)`, `chore(...)`).
