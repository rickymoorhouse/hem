VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

LDFLAGS := -X main.version=$(VERSION)

# Platforms built by build-all (and the release archives)
PLATFORMS := darwin-arm64 linux-amd64 linux-arm64

.PHONY: build build-all $(PLATFORMS:%=build-%) test vet clean

# Native build for the current platform
build:
	go build -ldflags "$(LDFLAGS)" -o bin/hem ./cmd/hem

# Cross-compiled builds
build-darwin-arm64:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/hem-darwin-arm64 ./cmd/hem

build-linux-amd64:
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/hem-linux-amd64 ./cmd/hem

build-linux-arm64:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/hem-linux-arm64 ./cmd/hem

# Build every supported platform
build-all: $(PLATFORMS:%=build-%)

test:
	go test ./...

vet:
	go vet ./...

clean:
	rm -rf bin
