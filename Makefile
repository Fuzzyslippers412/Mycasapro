.PHONY: setup ensure-web-deps verify test test-app test-cli test-web test-postgres test-e2e build build-app build-cli build-web run-db stop-db run-app run-app-memory run-web local-up local-down tunnel-up tunnel-down

ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))

setup:
	cd "$(ROOT)/app" && go mod download
	cd "$(ROOT)/cli" && go mod download
	$(MAKE) ensure-web-deps

ensure-web-deps:
	@if [ ! -d "$(ROOT)/web/node_modules" ]; then \
		echo "web dependencies not found; running npm ci"; \
		cd "$(ROOT)/web" && npm ci; \
	fi

test: test-app test-cli test-web

verify: test build

test-app:
	cd "$(ROOT)/app" && go test ./...

test-cli:
	cd "$(ROOT)/cli" && go test ./...

test-postgres:
	sh "$(ROOT)/infra/test-postgres.sh"

test-web:
	$(MAKE) ensure-web-deps
	cd "$(ROOT)/web" && npm run check

test-e2e:
	$(MAKE) ensure-web-deps
	cd "$(ROOT)/web" && npm run test:e2e

build: build-app build-cli build-web

build-app:
	mkdir -p "$(ROOT)/bin"
	cd "$(ROOT)/app" && go build -o "$(ROOT)/bin/mycasapro-server" ./cmd/server

build-cli:
	mkdir -p "$(ROOT)/bin"
	cd "$(ROOT)/cli" && go build -o "$(ROOT)/bin/mycasapro" ./cmd/mycasapro

build-web:
	$(MAKE) ensure-web-deps
	cd "$(ROOT)/web" && npm run build

run-db:
	docker compose -f "$(ROOT)/infra/docker-compose.postgres.yml" up -d

stop-db:
	docker compose -f "$(ROOT)/infra/docker-compose.postgres.yml" down

run-app:
	APP_ADDR=:8081 APP_WEB_URL=http://localhost:3000 APP_STORE_BACKEND=postgres APP_DATABASE_URL=postgres://mycasapro:mycasapro_local@localhost:5432/mycasapro?sslmode=disable APP_AUTO_MIGRATE=true go run "$(ROOT)/app/cmd/server"

run-app-memory:
	APP_ADDR=:8081 APP_WEB_URL=http://localhost:3000 APP_STORE_BACKEND=memory go run "$(ROOT)/app/cmd/server"

run-web:
	$(MAKE) ensure-web-deps
	cd "$(ROOT)/web" && npm run dev

local-up:
	docker compose -f "$(ROOT)/infra/docker-compose.local-build.yml" up --build -d

local-down:
	docker compose -f "$(ROOT)/infra/docker-compose.local-build.yml" down

tunnel-up:
	sh "$(ROOT)/infra/tunnel-up.sh"

tunnel-down:
	sh "$(ROOT)/infra/tunnel-down.sh"
