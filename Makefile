include .env
export

export PROJECT_ROOT=$(shell pwd)

env-up:
	docker compose up -d postgres

env-down:
	docker compose down postgres

env-cleanup:
	@read -p "Delete all volume env files? Risk of data loss. [y/N]: " ans; \
	if [ "$$ans" = "y" ]; then \
		make env-down && \
		rm -rf out/pgdata && \
		echo "Env files have been cleared"; \
	else \
		echo "Env cleanup cancelled"; \
	fi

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
