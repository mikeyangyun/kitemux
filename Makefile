.PHONY: build install web check test-ssh test-browser run manage wifi dev-api dev-web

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

test-ssh: build
	python3 tests/ssh_loopback.py

test-browser: build
	python3 -B tests/browser_loopback.py

run: build
	./bin/kitemux serve

manage: build
	./bin/kitemux serve --manage

wifi: build
	./bin/kitemux serve --manage --lan

dev-api:
	go run ./cmd/kitemux serve

dev-web:
	pnpm --dir web dev
