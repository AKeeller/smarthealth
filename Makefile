ifndef VERSION
VERSION := $(shell bash packaging/version.sh)
endif
COMMIT := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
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

packages:
	@echo "$(VERSION)" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$$' || { echo 'Packaging requires a release tag or VERSION=X.Y.Z' >&2; exit 1; }
	$(MAKE) binaries VERSION="$(VERSION)"
	bash packaging/release.sh "$(VERSION)"
