.PHONY: dev-server dev-web build test seed

build-web:
	cd web && npm run build

build: build-web
	cd server && go build -ldflags="-s -w" -o ../rpl-server ./cmd/rpl-server

seed:
	cd server && go run ./cmd/rpl-seed --root ../..

test:
	cd server && go test -race -v ./...
	cd web && npm run typecheck

dev-server:
	cd server && go run ./cmd/rpl-server

dev-web:
	cd web && npm run dev
