VERSION ?= dev
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)

.PHONY: build test vet lint check docker-build

build:
	go build -trimpath -ldflags "$(LDFLAGS)" ./cmd/mihomo-exporter

test:
	go test ./...

vet:
	go vet ./...

lint: vet
	@files="$$(gofmt -l cmd internal)" || exit 1; \
	test -z "$$files" || { printf '%s\n' "$$files"; exit 1; }

check: test lint build

docker-build:
	docker build -t mihomo-exporter:local .
