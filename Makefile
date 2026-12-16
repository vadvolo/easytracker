# EasyTracker Makefile

# Variables
BINARY_NAME=easytracker
GO=go
GOFLAGS=-v
BUILD_DIR=build

# Default target
.DEFAULT_GOAL := help

# Help command
.PHONY: help
help: ## Show this help message
	@echo "Usage: make [target]"
	@echo ""
	@echo "Available targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-15s %s\n", $$1, $$2}'

# Run commands
.PHONY: run
run: ## Run the application in server mode
	$(GO) run main.go

.PHONY: run-local
run-local: ## Run the application in local mode (specify LOCAL_DIR)
	@if [ -z "$(LOCAL_DIR)" ]; then \
		echo "Error: LOCAL_DIR not specified. Usage: make run-local LOCAL_DIR=/path/to/notes"; \
		exit 1; \
	fi
	LOCAL_DIR=$(LOCAL_DIR) $(GO) run main.go

.PHONY: run-auth
run-auth: ## Run with basic auth enabled (admin/admin)
	AUTH_MODE=basic BASIC_USERNAME=admin BASIC_PASSWORD=admin $(GO) run main.go

.PHONY: run-dev
run-dev: ## Run with development settings and auto-reload
	PORT=8080 DATA_DIR=./data $(GO) run main.go

# Build commands
.PHONY: build
build: ## Build the binary
	$(GO) build $(GOFLAGS) -o $(BINARY_NAME) .

.PHONY: build-all
build-all: ## Build for multiple platforms
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin GOARCH=amd64 $(GO) build -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-amd64 .
	GOOS=darwin GOARCH=arm64 $(GO) build -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-arm64 .
	GOOS=linux GOARCH=amd64 $(GO) build -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 .
	GOOS=linux GOARCH=arm64 $(GO) build -o $(BUILD_DIR)/$(BINARY_NAME)-linux-arm64 .
	GOOS=windows GOARCH=amd64 $(GO) build -o $(BUILD_DIR)/$(BINARY_NAME)-windows-amd64.exe .

.PHONY: install
install: ## Install the binary to $GOPATH/bin
	$(GO) install $(GOFLAGS) .

# Test commands
.PHONY: test
test: ## Run tests
	$(GO) test -v ./...

.PHONY: test-coverage
test-coverage: ## Run tests with coverage
	$(GO) test -v -cover ./...

.PHONY: test-race
test-race: ## Run tests with race detector
	$(GO) test -v -race ./...

# Development commands
.PHONY: fmt
fmt: ## Format code
	$(GO) fmt ./...
	gofmt -w .

.PHONY: lint
lint: ## Run linter (requires golangci-lint)
	@which golangci-lint > /dev/null || (echo "golangci-lint not found. Install it from https://golangci-lint.run/usage/install/" && exit 1)
	golangci-lint run

.PHONY: vet
vet: ## Run go vet
	$(GO) vet ./...

.PHONY: mod
mod: ## Download and tidy modules
	$(GO) mod download
	$(GO) mod tidy

.PHONY: mod-update
mod-update: ## Update all dependencies
	$(GO) get -u ./...
	$(GO) mod tidy

# Clean commands
.PHONY: clean
clean: ## Clean build artifacts
	@rm -f $(BINARY_NAME)
	@rm -rf $(BUILD_DIR)
	@rm -f *.out
	@rm -f *.test
	@echo "Cleaned build artifacts"

.PHONY: clean-data
clean-data: ## Clean data directory (careful!)
	@echo "Warning: This will delete all project data!"
	@echo "Press Ctrl+C to cancel, or Enter to continue..."
	@read confirm
	@rm -rf data/*.md
	@echo "Cleaned data directory"

# Docker commands (for future use)
.PHONY: docker-build
docker-build: ## Build Docker image
	docker build -t $(BINARY_NAME):latest .

.PHONY: docker-run
docker-run: ## Run in Docker container
	docker run -p 8080:8080 -v $(PWD)/data:/app/data $(BINARY_NAME):latest

# Development setup
.PHONY: setup
setup: ## Setup development environment
	@echo "Setting up development environment..."
	$(GO) mod download
	@mkdir -p data
	@touch data/.gitkeep
	@cp -n .env.example .env 2>/dev/null || true
	@echo "Development environment ready!"

# Quick commands
.PHONY: dev
dev: fmt vet run ## Format, vet, and run

.PHONY: check
check: fmt vet test ## Format, vet, and test

# Git commands
.PHONY: commit
commit: ## Create a git commit (use MSG="commit message")
	@if [ -z "$(MSG)" ]; then \
		echo "Error: MSG not specified. Usage: make commit MSG=\"your message\""; \
		exit 1; \
	fi
	git add -A && git commit -m "$(MSG)"

.PHONY: push
push: ## Push to remote repository
	git push origin main