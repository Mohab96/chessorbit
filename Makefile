# ChessOrbit — developer entrypoints. Deployment details live in spec.md §13.
SHELL := /bin/bash
APP   := app
WEB   := web

.PHONY: help dev down migrate seed test test-backend test-integration test-frontend build run-api run-worker fmt vet import-puzzles deploy

help:
	@echo "ChessOrbit targets:"
	@echo "  make dev             docker compose: Postgres + API + worker + web (hot reload)"
	@echo "  make down            stop the dev stack"
	@echo "  make migrate         apply SQL migrations to DATABASE_URL"
	@echo "  make seed            demo user + pre-analyzed fixture games (no engine needed)"
	@echo "  make test            backend + frontend test suites"
	@echo "  make test-integration  full engine pipeline test (needs Stockfish 16+)"
	@echo "  make build           compile Go binaries (app/bin) and the web bundle"
	@echo "  make run-api         run the API on PORT (default 8787)"
	@echo "  make run-worker      run the analysis worker (needs Stockfish 16+)"
	@echo "  make import-puzzles  download + import the Lichess puzzle database"
	@echo "  make deploy          pull, build, restart systemd units (on the VPS)"

dev:
	docker compose -f docker-compose.dev.yml up --build

down:
	docker compose -f docker-compose.dev.yml down

migrate:
	cd $(APP) && go run ./cmd/admin migrate

seed:
	cd $(APP) && go run ./cmd/admin seed

backfill-narratives:
	cd $(APP) && go run ./cmd/admin backfill-narratives

test: test-backend test-frontend

test-backend:
	cd $(APP) && go test ./...

test-integration:
	cd $(APP) && go test -tags integration -count=1 ./...

test-frontend:
	cd $(WEB) && npm test

build:
	cd $(APP) && go build -o bin/server ./cmd/server \
		&& go build -o bin/worker ./cmd/worker \
		&& go build -o bin/admin ./cmd/admin
	cd $(WEB) && npm ci && npm run build

run-api:
	cd $(APP) && go run ./cmd/server

run-worker:
	cd $(APP) && go run ./cmd/worker

fmt:
	cd $(APP) && gofmt -w .

vet:
	cd $(APP) && go vet ./...

import-puzzles:
	$(APP)/scripts/import_puzzles.sh

# Deploy procedure (spec §13): pull, build, restart units.
# Assumes /opt/chessorbit holds the binaries + web build and systemd units
# app-api/app-worker (see deploy/*.service.example).
deploy:
	git pull --ff-only
	cd $(WEB) && npm ci && npm run build
	cd $(APP) && go build -o /opt/chessorbit/server ./cmd/server \
		&& go build -o /opt/chessorbit/worker ./cmd/worker \
		&& go build -o /opt/chessorbit/admin ./cmd/admin
	set -a; . /etc/chessorbit/env; set +a; /opt/chessorbit/admin migrate -dir "$(CURDIR)/$(APP)/migrations"
	sudo systemctl restart app-api app-worker
