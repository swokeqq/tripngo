
MIGRATIONS_DIR ?= ./migrations

export
-include .env

.PHONY: run generate migrate migrate-down lint test test-integration

run:
	go run ./cmd/trip-service

lint:
	golangci-lint run ./...

migrate:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" down

generate:
	go tool oapi-codegen \
  	-generate types,chi-server \
  	-package api \
  	-o internal/generated/api.gen.go \
 	contracts/openapi/trip-service.openapi.yaml
	go generate ./internal/...

test:
	mkdir -p bin
	go test -race -count=2 -coverprofile=bin/coverage.out ./...
	go tool cover -func=bin/coverage.out

test-integration:
	go test -race -count=2 -v -tags=integration ./internal/repository/...