.PHONY: test lint build
test:
	go test ./... -race -count=1
build:
	go build ./...
lint:
	go vet ./...