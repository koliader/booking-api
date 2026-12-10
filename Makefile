GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
COMPOSE := docker compose -f compose.yaml

.PHONY: env db-up db-stop db-reset run build test lint

# Creates app.env from app.env.example; never overwrites.
env: app.env

app.env: | app.env.example
	cp app.env.example $@

db-up:
	$(COMPOSE) up -d --wait postgres

db-stop:
	$(COMPOSE) stop

# Also deletes the data.
db-reset:
	$(COMPOSE) down -v

run: env db-up
	go run ./cmd

build:
	go build ./...

test:
	go test -race -count=1 ./...

lint:
	$(GOLANGCI_LINT) run ./...
