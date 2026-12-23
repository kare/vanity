.DEFAULT_GOAL := build

# Hidden directories are left out: .claude/worktrees has other checkouts.
GO_FILES = $(shell find . -path './.?*' -prune -o -name '*.go' -print)

.PHONY: build
build:
	go build ./...

.PHONY: test
test: staticcheck
	@files=$$(gofmt -s -l $(GO_FILES)) || exit 1; \
	test -z "$$files" || { echo "not formatted, run make fmt:" $$files >&2; exit 1; }
	go mod tidy -diff
	go -C tools mod tidy -diff
	go vet ./...
	go test -race ./...

.PHONY: fmt
fmt:
	gofmt -w -s $(GO_FILES)

.PHONY: staticcheck
staticcheck:
	go tool -modfile=tools/go.mod staticcheck ./...

.PHONY: vulncheck
vulncheck:
	go tool -modfile=tools/go.mod govulncheck ./...

# go test fuzzes one target at a time.
FUZZTIME = 30s

.PHONY: fuzz
fuzz:
	go test -run='^$$' -fuzz='^FuzzServeHTTP$$' -fuzztime=$(FUZZTIME) .
	go test -run='^$$' -fuzz='^FuzzURLOptions$$' -fuzztime=$(FUZZTIME) .

.PHONY: cover
cover:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out
	@$(RM) -f coverage.out
