GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
# Generated code is committed: regenerate with make sqlc, never edit it by hand.
SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
MIGRATE := go run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.3
COMPOSE := docker compose -f compose.yaml
MIGRATION_PATH := internal/store/db/migration

DB_URL := postgresql://root:secret@127.0.0.1:5435/booking?sslmode=disable
# A separate database for the integration tests, so they never touch dev data.
TEST_DB_URL := postgresql://root:secret@127.0.0.1:5435/booking_test?sslmode=disable

.PHONY: env up down db-up db-stop db-reset migrate-up migrate-down test-db sqlc run build test lint

# Creates app.env from app.env.example; never overwrites.
env: app.env

app.env: | app.env.example
	cp app.env.example $@

# The whole stack in containers: Postgres, migrations, then the API on :8090.
up: env
	$(COMPOSE) --profile app up -d --build --wait api

down:
	$(COMPOSE) --profile app down

db-up:
	$(COMPOSE) up -d --wait postgres

db-stop:
	$(COMPOSE) stop

# Also deletes the data.
db-reset:
	$(COMPOSE) down -v

migrate-up:
	$(MIGRATE) -path $(MIGRATION_PATH) -database "$(DB_URL)" up

# Rolls back one migration.
migrate-down:
	$(MIGRATE) -path $(MIGRATION_PATH) -database "$(DB_URL)" down 1

# Creates and migrates the test database; safe to repeat.
test-db: db-up
	$(COMPOSE) exec -T postgres sh -c "psql -U root -d booking -tc \"SELECT 1 FROM pg_database WHERE datname = 'booking_test'\" | grep -q 1 || psql -U root -d booking -c 'CREATE DATABASE booking_test'"
	$(MIGRATE) -path $(MIGRATION_PATH) -database "$(TEST_DB_URL)" up

sqlc:
	$(SQLC) generate

run: env db-up migrate-up
	go run ./cmd

build:
	go build ./...

# Integration tests run against TEST_DB_SOURCE (make test-db first) and are
# skipped when it is empty.
test:
	TEST_DB_SOURCE="$(TEST_DB_URL)" go test -race -count=1 -p 1 ./...

lint:
	$(GOLANGCI_LINT) run ./...
