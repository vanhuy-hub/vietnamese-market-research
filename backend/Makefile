include .env
export DATABASE_URL
MIGRATIONS_DIR := db/migration

.PHONY: db_schemas-export
db_schemas-export:
	docker exec -i postgres-db pg_dump --schema-only -U $(DB_USER) -d $(DB_NAME) > ./db/backup/schemas.backup.sql

.PHONY: db-export
db-export:
	docker exec -i postgres-db pg_dump -U $(DB_USER) -d $(DB_NAME) > ./db/backup/full.backup.sql

.PHONY: migrate-create
migrate-create:
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

.PHONY: migrate-up
migrate-up:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" up

.PHONY: migrate-up-one
migrate-up-one:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" up 1

.PHONY: migrate-down-one
migrate-down-one:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" down 1

.PHONY: migrate-version
migrate-version:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" version

.PHONY: migrate-goto
migrate-goto:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" goto $(version)

.PHONY: migrate-force
migrate-force:
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" force $(version)