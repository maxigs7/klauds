# Go port of klauds (docs/plans/multiplatform.md). The bash/Python CLI in bin/ and lib/ is unaffected.
GO       ?= go
VERSION  ?= $(shell cat VERSION)-dev
COMMIT   ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE     ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
PKG      := github.com/maxigs7/klauds/internal/version
LDFLAGS  := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE)
OUT      := build

.PHONY: help build router test integration cover lint fmt vuln tidy snapshot clean

## help: list targets
help:
	@sed -n 's/^## //p' $(MAKEFILE_LIST)

## build: build ./build/klauds for this OS
build:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(OUT)/ ./cmd/klauds

## router: build/klauds plus build/klauds-route and build/claude links (the router under its two names)
router: build
	ln -sf klauds $(OUT)/klauds-route
	ln -sf klauds $(OUT)/claude

## test: unit tests with the race detector, shuffled
test:
	$(GO) test -race -shuffle=on ./...

## integration: build the binary and run it as router against a stub claude
integration:
	$(GO) test -race -tags integration -run Integration ./cmd/...

## cover: tests with a coverage profile in build/coverage.out
cover:
	@mkdir -p $(OUT)
	$(GO) test -race -shuffle=on -coverprofile=$(OUT)/coverage.out ./...
	$(GO) tool cover -func=$(OUT)/coverage.out | tail -1

## lint: go vet + golangci-lint
lint:
	$(GO) vet ./...
	golangci-lint run ./...

## fmt: format with gofumpt + goimports (via golangci-lint)
fmt:
	golangci-lint fmt ./...

## vuln: known vulnerabilities in called code
vuln:
	govulncheck ./...

## tidy: go mod tidy, fail if go.mod/go.sum change
tidy:
	$(GO) mod tidy
	git diff --exit-code go.mod go.sum

## snapshot: cross-build every release target with GoReleaser into dist-go/ (no publish)
snapshot:
	goreleaser release --snapshot --clean

## clean: remove build outputs
clean:
	rm -rf $(OUT) dist-go
