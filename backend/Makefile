-include .env
export

.PHONY: build run-api run-ingester run-dispatcher test test-all lint fmt tidy \
        compose-up compose-down compose-logs compose-fresh \
        migrate-up migrate-down migrate-version db-migrate smoke \
        help test-integration swagger api-run run-swag-api \
				loadtest loadtest-up loadtest-seed loadtest-reset

# ── build ────────────────────────────────────────────────
build:
	go build -v -o bin/api ./cmd/api
	go build -v -o bin/ingester ./cmd/ingester
	go build -v -o bin/evm-ingester ./cmd/evm-ingester
	go build -v -o bin/dispatcher ./cmd/dispatcher
	go build -v -o bin/anchorer ./cmd/anchorer

run-api:
	go run ./cmd/api

run-ingester:
	go run ./cmd/ingester

run-dispatcher:
	go run ./cmd/dispatcher

# ── test ─────────────────────────────────────────────────
test:
	go test ./internal/usecase/... -race -count=1

test-all:
	go test ./... -race -count=1 -timeout 60s

# ── quality ──────────────────────────────────────────────
lint:
	golangci-lint run ./...

fmt:
	gofmt -w .

tidy:
	go mod tidy

# ── docker ───────────────────────────────────────────────
compose-up:
	docker compose up --build -d

compose-down:
	docker compose down

compose-logs:
	docker compose logs -f api ingester dispatcher

restart-api:
	docker compose restart api

restart-api-ingester:
	docker compose restart api ingester dispatcher

compose-fresh:
	docker compose down -v
	docker compose up --build -d

test-integration-no-db:
	go test -tags=integration ./...

TEST_DATABASE_URL ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(or $(POSTGRES_TEST_PORT),5439)/$(POSTGRES_DB)?sslmode=disable

test-http:
	go test -v ./internal/controller/http

test-integration:
	docker compose --profile test down -v postgres-test
	docker compose --profile test up -d postgres-test
	@echo "waiting for postgres-test..."
	@until docker compose exec -T postgres-test pg_isready -U $(POSTGRES_USER) -d $(POSTGRES_DB) > /dev/null 2>&1; do sleep 1; done
	docker run --rm \
		-v $(CURDIR)/migrations:/db/migrations \
		-e DATABASE_URL="postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@host.docker.internal:$(or $(POSTGRES_TEST_PORT),5439)/$(POSTGRES_DB)?sslmode=disable" \
		amacneil/dbmate:2 up
	DATABASE_URL="$(TEST_DATABASE_URL)" \
		go test -tags=integration ./internal/repo/... -v -race -count=1 -timeout 120s; \
		rc=$$?; \
		docker compose --profile test down -v postgres-test; \
		exit $$rc

# ── migrations ───────────────────────────────────────────
# The api binary applies pending migrations at boot (internal/app/migrate.go).
# These targets exist for manual control and golang-migrate CLI parity.
db-migrate:
	psql "postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@$(POSTGRES_HOST):$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=$(POSTGRES_SSLMODE)" \
		-v ON_ERROR_STOP=1 -f migrations/000001_baseline.sql

migrate-up:
	migrate -path migrations -database "postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@$(POSTGRES_HOST):$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=$(POSTGRES_SSLMODE)" up

migrate-down:
	migrate -path migrations -database "postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@$(POSTGRES_HOST):$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=$(POSTGRES_SSLMODE)" down 1

migrate-version:
	migrate -path migrations -database "postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@$(POSTGRES_HOST):$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=$(POSTGRES_SSLMODE)" version

# ── schema gate ──────────────────────────────────────────
smoke:
	DATABASE_URL="postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@$(POSTGRES_HOST):$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=$(POSTGRES_SSLMODE)" \
		bash scripts/smoke.sh

smoke-local:
	docker compose --profile test down -v postgres-test
	docker compose --profile test up -d postgres-test
	@until docker compose exec -T postgres-test pg_isready -U $(POSTGRES_USER) -d $(POSTGRES_DB) > /dev/null 2>&1; do sleep 1; done
	docker run --rm \
		-v $(CURDIR)/migrations:/db/migrations \
		-e DATABASE_URL="postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@host.docker.internal:$(or $(POSTGRES_TEST_PORT),5439)/$(POSTGRES_DB)?sslmode=disable" \
		amacneil/dbmate:2 up
	$(MAKE) smoke POSTGRES_HOST=localhost POSTGRES_PORT=$(or $(POSTGRES_TEST_PORT),5439); \
		rc=$$?; \
		docker compose --profile test down -v postgres-test; \
		exit $$rc

help:
	@grep -E '^[a-zA-Z_-]+:' Makefile | cut -d: -f1 | sort -u

gen-sdk-test:
	EMAIL="tenant_a@inlet.example" ./scripts/seed-sdk-test-key.sh

gen-sdk-test2:
	EMAIL="tenant_b@inlet.example" ./scripts/seed-sdk-test-key.sh

swag:
	swag init -g cmd/api/main.go -o docs --parseDependency

api-restart:
	docker compose build api
	docker compose up -d api

#outside docker run
swagger:
	swag init -g cmd/api/main.go -o docs --parseDependency

run-swag-api: swagger
	go run ./cmd/api

api-logs:
	docker compose build api
	docker compose up -d api
	docker compose logs -f api

admin-test:
	@test -n "$(ADMIN_EMAIL)" || (echo "usage: make admin-test ADMIN_EMAIL=you@example.com" && exit 1)
	ADMIN_EMAIL="$(ADMIN_EMAIL)" ./scripts/adm5-live-check.sh

chaos-alert:
	@test -n "$(ADMIN_EMAIL)" || (echo "usage: make chaos-alert ADMIN_EMAIL=you@example.com" && exit 1)
	ADMIN_EMAIL="$(ADMIN_EMAIL)" ./scripts/chaos-alerts.sh

execute-chaos-alert:
	chmod +x ./scripts/chaos-alerts.sh

LOAD_NETWORK := $(notdir $(CURDIR))_inlet-network
LOAD_VOLUME  := $(notdir $(CURDIR))_postgres_load_data
LOAD_PORT    ?= $(or $(POSTGRES_LOAD_PORT),5440)
ROWS         ?= 100000
PENDING      ?= 1000

loadtest-up:
	docker compose --profile loadtest up -d --wait postgres-load
	docker run --rm --network $(LOAD_NETWORK) \
		-v $(CURDIR)/migrations:/db/migrations \
		-e DATABASE_URL="postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@postgres-load:5432/$(POSTGRES_DB)?sslmode=disable" \
		amacneil/dbmate:2 up

loadtest-seed:
	docker compose exec -T postgres-load psql -U $(POSTGRES_USER) -d $(POSTGRES_DB) \
		-v rows=$(ROWS) -v pending=$(PENDING) < loadtest/seed.sql

# Never `down -v` this profile: remove the one volume by name so the dev database is untouched.
loadtest-reset:
	docker compose --profile loadtest rm -sf postgres-load
	docker volume rm -f $(LOAD_VOLUME)

LOADTEST_URL = postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(LOAD_PORT)/$(POSTGRES_DB)?sslmode=disable

loadtest:
	LOADTEST_DATABASE_URL="$(LOADTEST_URL)" go test -tags=loadtest ./internal/loadtest/... -v -count=1 -timeout 6h
