# Contributing to InBoost LongRun Community Edition

1. Fork the repository and create a feature branch.
2. Run formatting, static analysis, and unit tests before opening a PR:
   ```bash
   make fmt vet test
   ```
3. Sign off commits (`git commit -s`) and accept [CLA.md](CLA.md) (Apache-style Copyright & Patent CLA so InBoost Technologies can distribute Contributions under BSL 1.1 / MIT and commercial licenses while you retain copyright ownership).
4. Keep the binary zero-dependency (`CGO_ENABLED=0`, standard library only) and 100% offline.
