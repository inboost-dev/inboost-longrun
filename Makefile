BINARY := inboost-longrun
DIST_DIR := dist

.PHONY: all build test vet fmt release packages clean audit-clean

all: fmt vet test build

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test -v ./...

build:
	CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o $(BINARY) .

release:
	./scripts/build.sh

packages: release
	python3 ./scripts/build_packages.py

audit-clean:
	@! go list -f '{{join .Deps "\n"}}' . | grep -qE '^(net(/.*)?|crypto/tls)$$'
	@! grep -nE '"net(/http|/rpc)?"|"crypto/tls"|https?://' *.go
	@! grep -nE '^require[[:space:]]' go.mod
	@! grep -rnI --exclude-dir=__pycache__ -E '(/home/|/Users/|/root/|BEGIN (RSA|OPENSSH|EC|PGP|PRIVATE) KEY|sk-[A-Za-z0-9]{16,}|ghp_[A-Za-z0-9]{16,}|github_pat_[A-Za-z0-9_]{16,}|gh[os]_[A-Za-z0-9]{16,}|AKIA[0-9A-Z]{16}|DCO-signed|DCO\.md|sales@inboost\.dev)' *.go README.md docs/ install.sh LICENSE NOTICE GO_LICENSE CLA.md SECURITY.md CONTRIBUTING.md inboost_rules*.md .github/ packaging/ skills/ .skills.json skills.index.json skills.sh server.json action.yml examples/ AGENTS.md .claude-plugin/ plugins/ scripts/

clean:
	rm -rf $(BINARY) $(DIST_DIR)
