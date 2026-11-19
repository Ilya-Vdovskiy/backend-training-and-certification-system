include .env
export

export PROJECT_ROOT=$(shell pwd)

.PHONY: env-up env-down env-cleanup env-port-forwarder-up env-port-forwarder-down \
	migrate-create migrate-action migrate-up migrate-down backend-system-run bootstrap seed-demo seed-learning \
	test verify-learning-api frontend-install frontend-dev frontend-check frontend-build

define run-migration
docker compose run --rm --no-deps postgres-migrate \
	-path /migrations \
	-database "postgres://$${POSTGRES_USER}:$${POSTGRES_PASSWORD}@postgres:5432/$${POSTGRES_DB}?sslmode=disable" \
	"$(1)"
endef

env-up:
	@docker compose up -d --wait --wait-timeout 90 postgres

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

env-port-forwarder-up: env-up
	@docker compose up -d --wait --wait-timeout 90 port-forwarder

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
	docker compose run --rm --no-deps postgres-migrate \
		create \
		-ext sql \
		-dir /migrations \
		-seq "$(seq)"

migrate-action: env-up
	@if [ -z "$(action)" ]; then \
		echo "A required parameter \"action\" is missing."; \
		echo ""; \
		echo "Example: make migrate-action action=up"; \
		echo ""; \
		exit 1; \
	fi; \
	$(call run-migration,$(action))

migrate-up: env-up
	@$(call run-migration,up)

migrate-down: env-up
	@$(call run-migration,down)

backend-system-run: migrate-up env-port-forwarder-up
	@export LOGGER_FOLDER="$${PROJECT_ROOT}/out/logs" && \
	export POSTGRES_HOST=localhost && \
	go run cmd/main.go

bootstrap: migrate-up env-port-forwarder-up
	@go run ./cmd/bootstrap

seed-demo: migrate-up env-port-forwarder-up
	@go run ./cmd/seed-demo

seed-learning: migrate-up env-port-forwarder-up
	@go run ./cmd/seed-learning

test:
	@go test ./cmd/... ./internal/...

# Requires a disposable local API and explicit QA_ALLOW_WRITES=isolated.
verify-learning-api:
	@node scripts/verify-learning.mjs

frontend-install:
	@npm --prefix web ci

frontend-dev:
	@npm --prefix web run dev

frontend-check:
	@npm --prefix web run check

frontend-build:
	@npm --prefix web run build
