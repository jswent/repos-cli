.PHONY: build test lint fmt install

build:
	go build -o bin/repos ./cmd/repos

test:
	go test -race ./...

lint:
	golangci-lint run

fmt:
	golangci-lint fmt

install:
	go install ./cmd/repos
