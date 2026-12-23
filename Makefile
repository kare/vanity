LANG := en_US.UTF-8
SHELL := /bin/bash
.SHELLFLAGS := --norc --noprofile -e -u -o pipefail -c
.DEFAULT_GOAL := build

name := kkn.fi/vanity/v2

GOIMPORTS := $(GOPATH)/bin/goimports

.PHONY: build
build:
	go build $(name)

.PHONY: test
test: staticcheck
	@files=$$(gofmt -s -l *.go) || exit 1; \
	test -z "$$files" || { echo "not formatted, run make fmt:" $$files >&2; exit 1; }
	go mod tidy -diff
	go -C tools mod tidy -diff
	go vet ./...
	go test -race ./...

$(GOIMPORTS):
	go install golang.org/x/tools/cmd/goimports@latest

.PHONY: fmt
fmt:
	gofmt -w -s *.go

.PHONY: goimports
goimports: fmt $(GOIMPORTS)
	$(GOIMPORTS) -w .

.PHONY: staticcheck
staticcheck:
	go tool -modfile=tools/go.mod staticcheck ./...

.PHONY: cover
cover:
	go test -coverprofile=coverage.out $(name)/...
	go tool cover -html=coverage.out
	@$(RM) -f coverage.out

.PHONY: heat
heat:
	go test -covermode=count -coverprofile=count.out $(name)/...
	go tool cover -html=count.out
	@$(RM) -f count.out

.PHONY: clean
clean:
	go clean
