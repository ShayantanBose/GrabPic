COMPOSE := docker compose -f deploy/docker-compose.yml
API_BIN := ./tmp/main
WORKER_BIN := ./tmp/worker
MIGRATE ?= migrate
MIGRATIONS_DIR := migrations

-include .env
DB_CONN_STRING ?= postgres://grabpic:grabpic@localhost:5433/grabpic?sslmode=disable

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
	$(MIGRATE) create -ext sql -dir $(MIGRATIONS_DIR) -seq "$$name"

migrate-up:
	$(MIGRATE) -path $(MIGRATIONS_DIR) -database "$(DB_CONN_STRING)" up

migrate-down:
	$(MIGRATE) -path $(MIGRATIONS_DIR) -database "$(DB_CONN_STRING)" down 1
