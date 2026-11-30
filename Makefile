IMAGE := tex-dev
GOOS := $(shell uname -s | tr '[:upper:]' '[:lower:]')
GOARCH := $(shell uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')
DOCKER_RUN := docker run --rm \
	-v "$(CURDIR)":/src \
	-v tex-go-build-cache:/root/.cache/go-build \
	-v tex-go-mod-cache:/go/pkg/mod \
	-e GOFLAGS=-buildvcs=false \
	$(IMAGE)

PLATFORMS := darwin/amd64 darwin/arm64 linux/amd64 linux/arm64

.PHONY: build dist test image

# Cross-compiles ./tex for the host. /usr/local/bin/tex links to it.
build: image
	$(DOCKER_RUN) env CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) \
		go build -trimpath -ldflags='-s -w' -o tex .

# Cross-compiles static binaries for every platform to dist/tex-<os>-<arch>.
dist: image
	$(DOCKER_RUN) sh -c '\
		set -e; \
		for platform in $(PLATFORMS); do \
			os=$${platform%/*}; arch=$${platform#*/}; \
			CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch \
				go build -trimpath -ldflags="-s -w" -o dist/tex-$$os-$$arch .; \
			echo dist/tex-$$os-$$arch; \
		done'

# Runs gofmt, go vet, unit tests, and tmux integration tests in Linux.
test: image
	$(DOCKER_RUN) sh -c '\
		unformatted="$$(gofmt -l .)"; \
		if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi; \
		go vet ./... && go test ./...'

image:
	docker build -q -t $(IMAGE) . >/dev/null
