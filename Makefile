COMMIT = $(shell git rev-parse --short HEAD)
DATE = $(shell date -u "+%FT%TZ")
VERSION = $(shell git describe --tags --always --dirty="-dev")
VERSION_PKG := github.com/brunokktro/eksdemo/pkg/version

LDFLAGS += -s -w
LDFLAGS += -X $(VERSION_PKG).date=$(DATE)
LDFLAGS += -X $(VERSION_PKG).commit=$(COMMIT)
LDFLAGS += -X $(VERSION_PKG).version=$(VERSION)

build:
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)"

install:
	CGO_ENABLED=0 go install -ldflags "$(LDFLAGS)"

lint:
	golangci-lint run

# The checks of a change before it is sent: format, vet, tests, and the linters on the lines changed after
# LINT_BASE, the commit the change starts from. The vendored third_party/ is not ours to format.
LINT_BASE ?= origin/main
GO_FILES = $(shell git ls-files '*.go' | grep -v '^third_party/')

check:
	@unformatted="$$(gofmt -l $(GO_FILES))"; \
	if [ -n "$$unformatted" ]; then echo "not formatted, run gofmt -w on:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
	go test ./...
	golangci-lint run --new-from-rev=$(LINT_BASE) ./...

tidy:
	go mod tidy

.PHONY: build install lint check tidy


