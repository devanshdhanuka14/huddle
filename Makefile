# Makefile
-include .env
export

COMPOSE    := docker compose -f deploy/compose.yaml
MIGRATIONS := server/migrations

.PHONY: dev-deps dev-deps-down db-reset psql redis-cli migrate migrate-down migrate-status

# Start Postgres + Redis for daily development; waits until both are healthy.
dev-deps:
	$(COMPOSE) up -d --wait

# Stop them (data is kept in the volume).
dev-deps-down:
	$(COMPOSE) down

# Wipe the database completely, start fresh and re-apply all migrations.
db-reset:
	$(COMPOSE) down -v
	$(COMPOSE) up -d --wait
	$(MAKE) migrate

# Open a SQL prompt inside the Postgres container.
psql:
	$(COMPOSE) exec postgres psql -U huddle -d huddle

# Open a Redis prompt inside the Redis container.
redis-cli:
	$(COMPOSE) exec redis redis-cli

# Apply all migrations that haven't run yet.
migrate:
	goose -dir $(MIGRATIONS) postgres "$(DATABASE_URL)" up

# Undo the most recent migration.
migrate-down:
	goose -dir $(MIGRATIONS) postgres "$(DATABASE_URL)" down

# Show which migrations have run.
migrate-status:
	goose -dir $(MIGRATIONS) postgres "$(DATABASE_URL)" status