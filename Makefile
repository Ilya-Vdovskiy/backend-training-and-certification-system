include .env
export

export PROJECT_ROOT=$(shell pwd)

env-up:
	@docker compose up -d postgres

env-down:
	@docker compose down postgres

env-cleanup:
	@read -p "Delete all volume env files? Risk of data loss. [y/N]: " ans; \
	if [ "$$ans" = "y" ]; then \
		make env-down && \
		rm -rf out/pgdata && \
		echo "Env files have been cleared"; \
	else \
		echo "Env cleanup cancelled"; \
	fi

env-port-forwarder-up:
	@docker compose up -d port-forwarder

env-port-forwarder-down:
	@docker compose down port-forwarder

migrate-create:
	@if [ -z "$(seq)" ]; then \
		echo "A required parameter \"seq\" is missing."; \
		echo ""; \
		echo "Example: make migrate-create seq=init"; \
		echo ""; \
		exit 1; \
	fi; \
	docker compose run --rm postgres-migrate \
		create \
		-ext sql \
		-dir /migrations \
		-seq "$(seq)"

migrate-action:
	@if [ -z "$(action)" ]; then \
		echo "A required parameter \"action\" is missing."; \
		echo ""; \
		echo "Example: make migrate-action action=up"; \
		echo ""; \
		exit 1; \
	fi; \
	docker compose run --rm postgres-migrate \
		-path /migrations \
		-database postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@postgres:5432/${POSTGRES_DB}?sslmode=disable \
		"$(action)"

migrate-up:
	@make migrate-action action=up

migrate-down:
	@make migrate-action action=down

backend-system-run:
	@export LOGGER_FOLDER=${PROJECT_ROOT}/out/logs && \
	export POSTGRES_HOST=localhost && \
	go run cmd/main.go

bootstrap:
	@go run ./cmd/bootstrap

test:
	@go test ./cmd/... ./internal/...

frontend-install:
	@npm --prefix web ci

frontend-dev:
	@npm --prefix web run dev

frontend-check:
	@npm --prefix web run check

frontend-build:
	@npm --prefix web run build
