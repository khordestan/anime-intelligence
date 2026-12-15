.PHONY: fmt-check test test-race vet build run-api run-web check

fmt-check:
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "Run gofmt -w on:"; echo "$$unformatted"; exit 1; fi

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

build:
	go build ./...

run-api:
	go run ./cmd/api

run-web:
	cd web && npm run dev

check: fmt-check test test-race vet build
