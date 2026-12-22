.PHONY: build test check
build:
	CGO_ENABLED=0 go build -trimpath -o bin/dk ./cmd/dk
test:
	go test ./...
check: test
	go vet ./...
	test -z "$$(gofmt -l cmd internal examples scripts/benchmark *.go)"

.PHONY: dist
dist:
	./scripts/package.sh
