VERSION ?= 0.1.0
COMMIT := $(shell git rev-parse --short=12 HEAD)
BUILT := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
FLAGS = -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.built=$(BUILT)

.PHONY: build test check packages binaries
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(FLAGS)" ./cmd/smarthealth

test:
	go test ./...

check: test
	go vet ./...
	test -z "$$(gofmt -l cmd internal)"

binaries:
	@set -e; for arch in amd64 arm64 armhf i386; do \
	  case $$arch in armhf) cpu=arm ;; i386) cpu=386 ;; *) cpu=$$arch ;; esac; \
	  echo "Building Linux $$arch"; \
	  GOOS=linux GOARCH=$$cpu GOARM=7 CGO_ENABLED=0 go build -trimpath -ldflags "$(FLAGS)" -o dist/$$arch/smarthealth ./cmd/smarthealth; \
	done

packages: binaries
	bash packaging/release.sh "$(VERSION)"
