BIN_DIR ?= bin
BINARY  := $(BIN_DIR)/hz-openapi-gen

GOOS   ?= $(shell go env GOOS)
GOARCH ?= $(shell go env GOARCH)
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -ldflags "-s -w -X main.version=$(VERSION)"

SRC_PKGS := . ./internal/...

.DEFAULT_GOAL := help

.PHONY: help build install clean \
        fmt fmt-check lint lint-new test test-unit test-race test-generated \
        verify-mod vulncheck golden

# ── Help ──────────────────────────────────────────────────────────────

## help: show this help
help:
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  /' | column -t -s ':'

# ── Build ─────────────────────────────────────────────────────────────

## build: compile the binary into bin/ (static)
build:
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build $(LDFLAGS) -trimpath -o $(BINARY) .

## install: install the binary to $GOPATH/bin
install:
	go install $(LDFLAGS) .

## clean: remove build artifacts
clean:
	@rm -rf $(BIN_DIR)

# ── Quality ───────────────────────────────────────────────────────────

## fmt: format Go source files (gofmt + goimports from .golangci.yml)
fmt:
	golangci-lint fmt $(SRC_PKGS)

## fmt-check: fail on unformatted Go source files without rewriting them
fmt-check:
	golangci-lint fmt --diff $(SRC_PKGS)

## lint: check formatting, verify config and run the linter (source packages only)
lint: fmt-check
	golangci-lint config verify
	golangci-lint run $(SRC_PKGS)

## lint-new: run the linter on new/modified code only (since master)
lint-new:
	golangci-lint run --new-from-rev=origin/master $(SRC_PKGS)

## test: run all tests
test:
	timeout 10m go test -timeout 8m -p 2 -parallel 2 ./...

## test-unit: run unit tests only (-short, race detector)
test-unit:
	timeout 10m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...

## test-race: run all tests under the race detector
test-race:
	timeout 10m go test -race -timeout 8m -p 2 -parallel 2 ./...

## test-generated: build and vet the generated golden service (needs network)
test-generated:
	timeout 10m go test . -run TestGeneratedServiceCompiles -count=1 -timeout 8m -p 2 -parallel 2

## verify-mod: fail when go.mod or go.sum are not tidy, then verify module checksums
verify-mod:
	go mod tidy -diff
	go mod verify

## vulncheck: scan for known vulnerabilities (source packages only)
vulncheck:
	go tool govulncheck $(SRC_PKGS)

# ── Generate ──────────────────────────────────────────────────────────

## golden: regenerate golden output snapshots from testdata specs
golden:
	UPDATE_GOLDEN=1 timeout 10m go test -timeout 2m -p 2 -parallel 2 ./internal/generator/...
