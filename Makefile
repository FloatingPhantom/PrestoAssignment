DATABASE_URL ?= postgres://tou:tou@127.0.0.1:5433/tou_pricing?sslmode=disable
ADDR ?= :8080

.PHONY: test run migrate migrate-local fmt

test:
	go test ./...

run:
	DATABASE_URL="$(DATABASE_URL)" ADDR="$(ADDR)" go run ./cmd/api

migrate:
	docker compose exec -T db psql -U tou -d tou_pricing < migrations/0001_init.sql

migrate-local:
	psql "$(DATABASE_URL)" -f migrations/0001_init.sql

fmt:
	gofmt -w $$(find . -name '*.go' -print)