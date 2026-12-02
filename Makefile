VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/iprodev/LightWarp/internal/version.Version=$(VERSION)

.PHONY: build test lint release clean bench

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o lightwarp ./cmd/lightwarp

test:
	go test -race -count=1 ./...

lint:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && false)
	go vet ./...

release:
	scripts/build-release.sh $(VERSION)

# Runs the real binary against a local fake WARP edge (no Cloudflare needed).
bench: build
	go run ./tools/fakewarp -n 12 -dir ./fakewarp-bench & sleep 2; \
	./lightwarp run -c ./fakewarp-bench/config.yaml

clean:
	rm -rf dist lightwarp fakewarp-bench
