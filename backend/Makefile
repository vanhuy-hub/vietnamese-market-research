include .env
export DATABASE_URL
MIGRATIONS_DIR := db/migration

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