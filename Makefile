.PHONY: build install web check run dev-api dev-web

build: web
	go build -tags webui -o bin/kitemux ./cmd/kitemux

install:
	pnpm --dir web install --frozen-lockfile

web:
	pnpm --dir web build

check: web
	go vet -tags webui ./...
	go test ./...
	go test -tags webui ./...

run: build
	./bin/kitemux serve

dev-api:
	go run ./cmd/kitemux serve

dev-web:
	pnpm --dir web dev
