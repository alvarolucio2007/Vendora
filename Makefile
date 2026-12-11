.PHONY: migrateup migratedown migration test run sqlc lint gen
MIGRATIONS_PATH= ./database/migrations/
DB_URL = postgresql://admin:root@localhost:5432/vendora?sslmode=disable
migration:
	migrate create -seq -ext sql -dir $(MIGRATIONS_PATH) $(filter-out $@,$(MAKECMDGOALS))
migrateup:
	migrate -path=$(MIGRATIONS_PATH) -database "$(DB_URL)" -verbose up
migratedown:
	migrate -path=$(MIGRATIONS_PATH) -database "$(DB_URL)" -verbose down
test:
	go test -v -cover -short ./...
run:
	go run ./...
sqlc:
	sqlc generate
lint:
	golangci-lint run
gen:
	go generate ./...
oapi:
	oapi-codegen -config oapi-codegen.yaml api/openapi.yaml
