.PHONY: lint-fix verify test vet build

lint-fix:
	gofmt -w ./cmd ./internal

test:
	GOCACHE=/tmp/go-build go test ./...

vet:
	GOCACHE=/tmp/go-build go vet ./...

build:
	GOCACHE=/tmp/go-build go build ./cmd/codegentic

verify: test vet build
