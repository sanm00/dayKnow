.PHONY: build install test check
build:
	CGO_ENABLED=0 go build -trimpath -o bin/dk ./cmd/dk
install:
	CGO_ENABLED=0 go install -trimpath ./cmd/dk
	@target="$$(CGO_ENABLED=0 go list -f '{{.Target}}' ./cmd/dk)" || exit 1; \
	printf 'Installed %s\n' "$$target"; \
	if [ "$$(command -v dk)" != "$$target" ]; then \
		printf 'To use this dk, prepend %s to PATH.\n' "$${target%/*}"; \
	fi
test:
	go test ./...
check: test
	go vet ./...
	test -z "$$(gofmt -l cmd internal examples scripts/benchmark *.go)"

.PHONY: dist
dist:
	./scripts/package.sh

.PHONY: check-privacy
check-privacy: build
	go test -count=1 ./internal/privacy
	go test -count=1 ./internal/store -run '^TestPrivacy|^TestProtectedImport'
	python3 scripts/agent-check.py
