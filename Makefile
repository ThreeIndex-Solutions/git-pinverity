.PHONY: build test check dist

VERSION ?= dev
LDFLAGS = -s -w -X github.com/ThreeIndex-Solutions/git-pinverity/internal/cli.Version=$(VERSION)
BUILD = CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"

build:
	go build -trimpath -o bin/git-pinverity ./cmd/git-pinverity

test:
	go test ./... -count=1

check:
	test -z "$$(gofmt -l cmd internal)"
	go vet ./...
	go test ./... -count=1

dist:
	mkdir -p dist
	GOOS=darwin GOARCH=amd64 $(BUILD) -o dist/git-pinverity-darwin-amd64 ./cmd/git-pinverity
	GOOS=darwin GOARCH=arm64 $(BUILD) -o dist/git-pinverity-darwin-arm64 ./cmd/git-pinverity
	GOOS=linux GOARCH=amd64 $(BUILD) -o dist/git-pinverity-linux-amd64 ./cmd/git-pinverity
	GOOS=linux GOARCH=arm64 $(BUILD) -o dist/git-pinverity-linux-arm64 ./cmd/git-pinverity
	cd dist && shasum -a 256 git-pinverity-* > SHA256SUMS
