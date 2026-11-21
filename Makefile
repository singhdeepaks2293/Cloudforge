SHELL := /bin/bash
COMPOSE := docker compose -f deployments/compose/docker-compose.yml
CARGO ?= $(shell command -v cargo 2>/dev/null || echo $(HOME)/.cargo/bin/cargo)

.PHONY: help proto backend-build backend-test backend-vet engine-build engine-test frontend-install frontend-build frontend-test frontend-lint verify up down logs ps fmt clean

help: ## List available targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-18s %s\n", $$1, $$2}'

proto: ## Regenerate Go and Rust protobuf stubs
	protoc -I proto \
		--go_out=backend --go_opt=module=github.com/cloudforge/cloudforge/backend \
		--go-grpc_out=backend --go-grpc_opt=module=github.com/cloudforge/cloudforge/backend \
		proto/cloudforge/v1/common.proto proto/cloudforge/v1/network_engine.proto
	cd rust-network-engine && $(CARGO) build -p cloudforge-grpc-server

backend-build: ## Build the Go API
	cd backend && GOTOOLCHAIN=local go build ./...

backend-vet: ## Vet the Go API
	cd backend && GOTOOLCHAIN=local go vet ./...

backend-test: ## Run Go tests
	cd backend && GOTOOLCHAIN=local go test ./...

engine-build: ## Build the Rust engine (debug)
	cd rust-network-engine && $(CARGO) build --workspace

engine-test: ## Run Rust tests
	cd rust-network-engine && $(CARGO) test --workspace

frontend-install: ## Install frontend dependencies
	cd frontend && npm ci --no-audit --no-fund

frontend-build: ## Type-check and build the frontend
	cd frontend && npm run build

frontend-test: ## Run frontend unit tests
	cd frontend && npm test

frontend-lint: ## Lint the frontend
	cd frontend && npm run lint

verify: backend-vet backend-test engine-test frontend-build frontend-lint frontend-test ## Run every local check

up: ## Build and start the full stack
	$(COMPOSE) up -d --build

down: ## Stop the stack (volumes are kept)
	$(COMPOSE) down

logs: ## Follow stack logs
	$(COMPOSE) logs -f

ps: ## Show stack status
	$(COMPOSE) ps

fmt: ## Format Go and Rust sources
	cd backend && gofmt -w .
	cd rust-network-engine && $(CARGO) fmt --all

clean: ## Remove local build output
	rm -rf frontend/dist backend/bin
	cd rust-network-engine && $(CARGO) clean
