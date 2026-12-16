BINARY  := avo
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/tortoise10h/avo/cmd.Version=$(VERSION)

.DEFAULT_GOAL := help

.PHONY: help dev build install test vet clean

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  %-10s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: ## Run avo directly in dev mode (pass ARGS="...")
	go run . $(ARGS)

build: ## Build the ./avo binary
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

install: ## Install avo into GOPATH/bin (or GOBIN)
	go install -ldflags "$(LDFLAGS)" .

test: ## Run all unit tests
	go test -count=1 ./...

vet: ## Run go vet across all packages
	go vet ./...

clean: ## Remove built binary
	rm -f $(BINARY)
