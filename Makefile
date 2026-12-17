.PHONY: test lint build web-build
test:
	go test ./... -race -count=1
build:
	go build ./...
lint:
	go vet ./...
web-build:
	cd web && npm ci && npm run build