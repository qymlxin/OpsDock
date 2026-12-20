.PHONY: build build-minimal test test-arch test-m0 test-m1 test-m2 test-m6 test-m7 sqlc sdk-generate sdk-check clean

BINARY := bin/opsdock
VERSION ?= 0.1.0-dev
LDFLAGS := -ldflags "-X example.com/opsdock/internal/kernel.Version=$(VERSION)"

build:
	go build $(LDFLAGS) -o $(BINARY) ./cmd/opsdock

build-minimal:
	go build -tags opsdock_minimal $(LDFLAGS) -o bin/opsdock-minimal ./cmd/opsdock

test:
	go test -count=1 ./...

test-arch:
	go test -v -count=1 ./tests/arch/...

test-m0:
	go test -v -count=1 ./tests/m0/...

test-m1:
	go test -v -count=1 ./tests/m1/...

test-m2:
	go test -v -count=1 ./tests/storage/... ./tests/m2/...

test-m6:
	go test -v -count=1 ./tests/m6/...

test-m7:
	go test -v -count=1 ./tests/m7/...

sqlc:
	sqlc generate

sdk-generate:
	pnpm --filter @opsdock/sdk generate

sdk-check:
	pnpm --filter @opsdock/sdk check

clean:
	rm -rf bin/ var/
