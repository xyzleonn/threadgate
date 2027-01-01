# Schleuse – Entwicklungsbefehle. `make help` zeigt alle.
SHELL := /bin/bash
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: help dev check check-deploy check-desktop check-go check-web test build build-web fmt clean

help: ## Diese Hilfe
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  make %-10s %s\n", $$1, $$2}'

dev: ## Backend (Mock) + Frontend mit Hot Reload starten
	@./scripts/dev.sh

check: check-go check-web check-deploy check-desktop ## Alle Checks: Format, Lint, Typen, Tests, Build

check-deploy:
	./deploy/test-install.sh
	./deploy/test-blocklist.sh

check-desktop:
	./desktop/killswitch/test.sh
	./desktop/test-install.sh

check-go:
	@test -z "$$(gofmt -l cmd internal)" || { gofmt -l cmd internal; echo "gofmt: Dateien oben formatieren (make fmt)"; exit 1; }
	go vet ./cmd/... ./internal/...
	golangci-lint run ./cmd/... ./internal/...
	go test -race ./cmd/... ./internal/...

check-web: web/node_modules
	cd web && npm run lint && npm run check && npm test && npm run build

test: web/node_modules ## Nur Tests
	go test -race ./cmd/... ./internal/...
	cd web && npm test

build: build-web ## Linux-Binary (amd64) mit eingebettetem Panel nach bin/
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/schleuse-linux-amd64 ./cmd/schleuse
	@ls -lh bin/

build-web: web/node_modules
	cd web && npm run build

fmt: ## Code formatieren
	gofmt -w cmd internal
	cd web && npm run format

web/node_modules: web/package-lock.json
	cd web && npm ci
	@touch web/node_modules

clean: ## Build-Ausgaben und lokale Dev-Daten löschen
	rm -rf bin .dev internal/webui/static/app
