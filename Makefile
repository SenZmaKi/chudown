VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/SenZmaKi/chudown/app.Version=$(VERSION)

.PHONY: build install test fmt lint
build:
	go build -ldflags "$(LDFLAGS)" -o bin/chudown ./cmd/chudown
install: build
	mkdir -p $(HOME)/.local/bin
	ln -sf $(CURDIR)/bin/chudown $(HOME)/.local/bin/chudown

test:
	go test ./...
fmt:
	go run mvdan.cc/gofumpt@latest -w .
lint:
	go vet ./...
