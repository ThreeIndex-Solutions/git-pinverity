.PHONY: build test check

build:
	go build -trimpath -o bin/git-pinverity ./cmd/git-pinverity

test:
	go test ./... -count=1

check:
	test -z "$$(gofmt -l cmd internal)"
	go vet ./...
	go test ./... -count=1
