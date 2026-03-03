.PHONY: build test clean install run help

# Build variables
BINARY_NAME=quantum
MAIN_PATH=./cmd/quantum
BUILD_DIR=.
VERSION?=0.1.0

# Go parameters
GOCMD=go
GOBUILD=$(GOCMD) build
GOTEST=$(GOCMD) test
GOCLEAN=$(GOCMD) clean
GOGET=$(GOCMD) get

help: ## Show this help message
	@echo "QuantumHPC - Makefile commands:"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

build: ## Build the quantum binary
	@echo "⚛️  Building QuantumHPC..."
	$(GOBUILD) -o $(BUILD_DIR)/$(BINARY_NAME) -v $(MAIN_PATH)
	@echo "✓ Build complete: ./$(BINARY_NAME)"

test: ## Run all tests
	@echo "🧪 Running tests..."
	$(GOTEST) -v ./pkg/...

test-verbose: ## Run tests with verbose output
	@echo "🧪 Running tests (verbose)..."
	$(GOTEST) -v -race ./pkg/...

test-coverage: ## Run tests with coverage
	@echo "🧪 Running tests with coverage..."
	$(GOTEST) -coverprofile=coverage.out ./pkg/...
	$(GOCMD) tool cover -html=coverage.out -o coverage.html
	@echo "✓ Coverage report: coverage.html"

# Coverage targets for parser testing (Phase 6)
.PHONY: coverage coverage-html coverage-enforce

coverage: ## Run coverage for parser packages
	@echo "📊 Running parser coverage..."
	$(GOTEST) -coverprofile=coverage_parser.out ./pkg/hpcparser/... ./pkg/parser/...
	$(GOCMD) tool cover -func=coverage_parser.out

coverage-html: ## Generate HTML coverage report for parsers
	@echo "📊 Generating HTML coverage report..."
	$(GOTEST) -coverprofile=coverage_parser.out ./pkg/hpcparser/... ./pkg/parser/...
	$(GOCMD) tool cover -html=coverage_parser.out -o coverage_parser.html
	@echo "✓ Coverage report: coverage_parser.html"

coverage-enforce: ## Enforce coverage thresholds (95% parsers, 80% total)
	@./scripts/coverage.sh

# Fuzzing targets for parser robustness (Phase 6)
.PHONY: fuzz-ci fuzz-nightly

fuzz-ci: ## Run short fuzzing for CI (30s per target)
	@./scripts/fuzz-ci.sh

fuzz-nightly: ## Run extended fuzzing for nightly builds (10min per target)
	@./scripts/fuzz-nightly.sh

clean: ## Clean build artifacts
	@echo "🧹 Cleaning..."
	$(GOCLEAN)
	rm -f $(BUILD_DIR)/$(BINARY_NAME)
	rm -f sbatch squeue scancel sinfo sacct
	rm -f coverage.out coverage.html
	@echo "✓ Clean complete"

deps: ## Install/update dependencies
	@echo "📦 Installing dependencies..."
	$(GOGET) github.com/spf13/cobra
	$(GOCMD) mod tidy
	@echo "✓ Dependencies installed"

install: build ## Build and install to /usr/local/bin
	@echo "📥 Installing quantum to /usr/local/bin..."
	sudo cp $(BUILD_DIR)/$(BINARY_NAME) /usr/local/bin/$(BINARY_NAME)
	@echo "✓ Installed: /usr/local/bin/$(BINARY_NAME)"
	@echo ""
	@echo "Create Slurm compatibility symlinks:"
	@echo "  sudo ln -s /usr/local/bin/quantum /usr/local/bin/sbatch"
	@echo "  sudo ln -s /usr/local/bin/quantum /usr/local/bin/squeue"
	@echo "  sudo ln -s /usr/local/bin/quantum /usr/local/bin/scancel"

symlinks: build ## Create local Slurm symlinks (for testing)
	@echo "🔗 Creating Slurm compatibility symlinks..."
	ln -sf $(PWD)/$(BINARY_NAME) sbatch
	ln -sf $(PWD)/$(BINARY_NAME) squeue
	ln -sf $(PWD)/$(BINARY_NAME) scancel
	ln -sf $(PWD)/$(BINARY_NAME) sinfo
	ln -sf $(PWD)/$(BINARY_NAME) sacct
	@echo "✓ Symlinks created:"
	@ls -la sbatch squeue scancel sinfo sacct

run: build ## Build and run with test fixture
	@echo "🚀 Running QuantumHPC with test job..."
	./$(BINARY_NAME) submit test/fixtures/pytorch_train.sh

run-sbatch: symlinks ## Test sbatch compatibility
	@echo "🚀 Testing sbatch compatibility..."
	./sbatch test/fixtures/pytorch_train.sh

fmt: ## Format Go code
	@echo "💅 Formatting code..."
	$(GOCMD) fmt ./...
	@echo "✓ Format complete"

vet: ## Run go vet
	@echo "🔍 Running go vet..."
	$(GOCMD) vet ./...
	@echo "✓ Vet complete"

lint: ## Run linting (requires golangci-lint)
	@echo "🔍 Running linters..."
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		echo "⚠️  golangci-lint not installed. Install: https://golangci-lint.run/usage/install/"; \
	fi

check: fmt vet test ## Run fmt, vet, and test
	@echo "✓ All checks passed"

dev: clean build symlinks ## Clean, build, and create symlinks (dev workflow)
	@echo "✓ Dev environment ready"
	@echo ""
	@echo "Try: ./sbatch test/fixtures/pytorch_train.sh"

release: ## Build release binaries (AMD64 only)
	@echo "📦 Building release binaries..."
	@mkdir -p dist
	GOOS=linux GOARCH=amd64 $(GOBUILD) -ldflags="-s -w -X main.version=$(VERSION)" -o dist/$(BINARY_NAME)-linux-amd64 $(MAIN_PATH)
	GOOS=darwin GOARCH=amd64 $(GOBUILD) -ldflags="-s -w -X main.version=$(VERSION)" -o dist/$(BINARY_NAME)-darwin-amd64 $(MAIN_PATH)
	@echo "✓ Release binaries built in dist/"
	@ls -lh dist/

release-checksums: release ## Create checksums for release binaries
	@echo "🔐 Creating checksums..."
	cd dist && sha256sum $(BINARY_NAME)-linux-amd64 > $(BINARY_NAME)-linux-amd64.sha256
	cd dist && sha256sum $(BINARY_NAME)-darwin-amd64 > $(BINARY_NAME)-darwin-amd64.sha256
	@echo "✓ Checksums created"
	@cat dist/*.sha256

all: clean deps build test ## Clean, install deps, build, and test
	@echo "✓ Full build complete"

.DEFAULT_GOAL := help
