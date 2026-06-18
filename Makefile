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