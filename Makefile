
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
	awk '/\/internal\/(domain|usecase)\// { total += $$2; if ($$3 > 0) covered += $$2 } \
		END { if (!total) exit 1; printf "domain + usecase: %.1f%% (%d/%d)\n", 100*covered/total, covered, total; \
		if (2*covered < total) exit 1 }' bin/coverage.out

test-integration:
	go test -race -count=2 -v -tags=integration ./internal/repository/...
