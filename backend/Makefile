COMPOSE := docker compose -f deploy/docker-compose.yml
API_BIN := ./tmp/main
WORKER_BIN := ./tmp/worker

.PHONY: run dev build build-worker test lint \
        up down logs restart clean vendor \
        migrate-create migrate-up migrate-down

# ── local dev ────────────────────────────────────────────────────────────────

run:
	go run ./cmd/api

dev:
	air -c .air.toml

build:
	CGO_ENABLED=0 go build -ldflags="-w -s" -o $(API_BIN) ./cmd/api

build-worker:
	CGO_ENABLED=0 go build -ldflags="-w -s" -o $(WORKER_BIN) ./cmd/worker

test:
	go test ./...

lint:
	golangci-lint run ./...

vendor:
	go mod tidy && go mod vendor

clean:
	rm -rf tmp/ app.log

# ── docker ───────────────────────────────────────────────────────────────────

up:
	$(COMPOSE) up -d

services:
	$(COMPOSE) up -d postgres redis

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f

restart:
	$(COMPOSE) restart

# ── migrations ───────────────────────────────────────────────────────────────

migrate-create:
	@read -p "Migration name: " name; \
	  timestamp=$$(date +%Y%m%d%H%M%S); \
	  touch migrations/$${timestamp}_$${name}.up.sql migrations/$${timestamp}_$${name}.down.sql; \
	  echo "Created migrations/$${timestamp}_$${name}.{up,down}.sql"

migrate-up:
	@echo "Run your migration tool here (e.g. goose, migrate)"

migrate-down:
	@echo "Run your migration tool here (e.g. goose, migrate)"
