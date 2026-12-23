.DEFAULT_GOAL := build

.PHONY: build
build:
	go build ./...

.PHONY: test
test: staticcheck
	@files=$$(gofmt -s -l *.go) || exit 1; \
	test -z "$$files" || { echo "not formatted, run make fmt:" $$files >&2; exit 1; }
	go mod tidy -diff
	go -C tools mod tidy -diff
	go vet ./...
	go test -race ./...

.PHONY: fmt
fmt:
	gofmt -w -s *.go

.PHONY: staticcheck
staticcheck:
	go tool -modfile=tools/go.mod staticcheck ./...

.PHONY: cover
cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out
	@$(RM) -f coverage.out
