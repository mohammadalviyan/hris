# HRIS root Makefile. Run `make help` for the list of targets.
# Backend commands run inside backend/, frontend commands through
# `pnpm --dir frontend <script>`.

SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := help

# Load .env (or .env.example when .env is missing) and export it to every
# recipe, including docker compose.
ENV_FILE ?= $(if $(wildcard .env),.env,.env.example)
include $(ENV_FILE)
export

# Pinned tool versions. Go itself is pinned by the toolchain line in
# backend/go.mod; Node by frontend/.nvmrc; pnpm by packageManager in
# frontend/package.json.
GOLANGCI_LINT_VERSION := v2.15.0
GOVULNCHECK_VERSION   := v1.10.0
GOOSE_VERSION         := v3.30.2

GOLANGCI_LINT := golangci-lint
GOVULNCHECK   := go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
GOOSE         := go run github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION)
MIGRATIONS    := backend/migrations
FE            := pnpm --dir frontend
COMPOSE       := docker compose

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z_-]+:.*## / {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)

# --- Dependencies (postgres, minio, mailpit) --------------------------------

.PHONY: up down reset-db logs
up: ## Start postgres, minio and mailpit and wait until healthy
	$(COMPOSE) up -d --wait

down: ## Stop the dependencies (data is kept)
	$(COMPOSE) down

reset-db: ## Stop the dependencies and delete their data volumes
	$(COMPOSE) down -v

logs: ## Follow the dependency logs
	$(COMPOSE) logs -f

# --- Development --------------------------------------------------------------

.PHONY: dev run-api run-worker fe-install
dev: up migrate fe-install ## Start deps, migrate, then run the API (:8081) and the web app (:5173)
	@echo "API: http://localhost:8081/healthz   Web: http://localhost:5173   Mail: http://localhost:$(MAILPIT_UI_PORT)"
	@trap 'trap - INT TERM EXIT; kill 0' INT TERM EXIT; \
	(cd backend && go run ./cmd/api) & \
	$(FE) dev & \
	wait

run-api: ## Run only the API
	cd backend && go run ./cmd/api

run-worker: ## Run only the job worker
	cd backend && go run ./cmd/worker

fe-install: ## Install frontend dependencies from the lockfile
	$(FE) install --frozen-lockfile

# --- Checks -------------------------------------------------------------------

.PHONY: lint lint-backend lint-frontend test test-backend test-frontend build build-backend build-frontend
lint: lint-backend lint-frontend ## Lint and typecheck both sides

lint-backend: ## gofmt check, golangci-lint, go build
	@unformatted="$$(cd backend && gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "gofmt needed:"; echo "$$unformatted"; exit 1; fi
	@installed="$$($(GOLANGCI_LINT) version --short 2>/dev/null || true)"; \
	if [ "v$${installed#v}" != "$(GOLANGCI_LINT_VERSION)" ]; then \
	  echo "warning: golangci-lint $${installed:-not found}, CI uses $(GOLANGCI_LINT_VERSION)"; fi
	cd backend && $(GOLANGCI_LINT) run ./...
	cd backend && go build ./...

lint-frontend: fe-install ## eslint, tsc and prettier check
	$(FE) lint
	$(FE) typecheck
	$(FE) format:check

test: test-backend test-frontend ## Run all tests

test-backend: test-db ## go test -race (integration tests use TEST_DATABASE_URL: hris_test)
	cd backend && go test -race ./...

test-frontend: fe-install ## vitest
	$(FE) test

build: build-backend build-frontend ## Build binaries and the web bundle

build-backend: ## Build api, worker and hrisctl into backend/bin
	cd backend && go build -trimpath -o bin/ ./cmd/...

build-frontend: fe-install ## Vite production build
	$(FE) build

# --- Database -----------------------------------------------------------------

.PHONY: migrate migrate-down migrate-status migration seed test-db
# The integration tests get their own database so they never write into the
# dev data. The guard compares the database names (URL path) of the URLs.
test-db: up ## Create the test database of TEST_DATABASE_URL (hris_test) if missing; safe to rerun
	@dbname() { u="$${1%%\?*}"; echo "$${u##*/}"; }; \
	dev="$$(dbname "$$DATABASE_URL")"; test="$$(dbname "$${TEST_DATABASE_URL:-}")"; \
	owner="$$(dbname "$${TEST_DATABASE_OWNER_URL:-}")"; \
	if [ -z "$$test" ] || [ "$$test" = "$$dev" ] || [ "$$owner" != "$$test" ]; then \
	  echo "test-db: TEST_DATABASE_URL and TEST_DATABASE_OWNER_URL must name the same database,"; \
	  echo "  other than the dev database '$$dev' (DATABASE_URL); see .env.example (hris_test)"; \
	  exit 1; \
	fi; \
	$(COMPOSE) exec -T -e POSTGRES_TEST_DB="$$test" postgres sh -s < backend/dev/postgres-init.sh

seed: migrate ## Create the dev tenant nusantara (http://nusantara.localhost:5173); safe to rerun
	sh backend/dev/seed.sh

migrate: up ## Apply all migrations as the schema owner
	@if compgen -G "$(MIGRATIONS)/*.sql" > /dev/null; then \
	  $(GOOSE) -dir $(MIGRATIONS) postgres "$$DATABASE_OWNER_URL" up; \
	else echo "no migrations yet in $(MIGRATIONS)"; fi

migrate-down: ## Roll back the latest migration
	$(GOOSE) -dir $(MIGRATIONS) postgres "$$DATABASE_OWNER_URL" down

migrate-status: ## Show migration status
	$(GOOSE) -dir $(MIGRATIONS) postgres "$$DATABASE_OWNER_URL" status

migration: ## Create a migration: make migration name=create_tenants
	@test -n "$(name)" || { echo "usage: make migration name=<snake_case_name>"; exit 1; }
	$(GOOSE) -dir $(MIGRATIONS) -s create $(name) sql

# --- Code generation ----------------------------------------------------------

# Go generators run through //go:generate directives (tools pinned with
# `tool` lines in backend/go.mod), so this target needs no change when a
# generator is added. The TS client comes from frontend's gen:api script.
.PHONY: gen gen-check
gen: fe-install ## Generate Go and TS code from contracts (OpenAPI, sqlc)
	cd backend && go generate ./...
	$(FE) gen:api

gen-check: gen ## Fail when generated code is out of date (run on a clean tree, as CI does)
	@git diff --exit-code || { echo "generated code differs from the contracts: run make gen and commit"; exit 1; }
	@test -z "$$(git ls-files --others --exclude-standard)" || { echo "untracked files after make gen:"; git ls-files --others --exclude-standard; exit 1; }

# --- Security -----------------------------------------------------------------

.PHONY: audit
audit: ## govulncheck + pnpm audit (high and above)
	cd backend && $(GOVULNCHECK) ./...
	$(FE) audit --audit-level high
