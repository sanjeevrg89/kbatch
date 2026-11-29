# kbatch - HPC Job Script Parser, Translator & Intelligence Engine
# https://github.com/sanjeevrg89/kbatch

BINARY     := kbatch
PLAYGROUND := kbatch-playground
CMD        := ./cmd/kbatch/
OUTDIR     := bin
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
DATE       ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
GOFLAGS    := -trimpath
LDFLAGS    := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)
PACKAGES   := ./...
FUZZ_TIME  ?= 30s

# Colors
GREEN  := \033[32m
RED    := \033[31m
CYAN   := \033[36m
BOLD   := \033[1m
RESET  := \033[0m

.DEFAULT_GOAL := help
.PHONY: all build install test test-race test-fuzz lint cover clean fmt vet tidy snapshot docker check help

## -------- Essential --------

build: ## Build the kbatch binary
	@mkdir -p $(OUTDIR)
	@printf "$(CYAN)Building $(BINARY)...$(RESET)\n"
	@go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(OUTDIR)/$(BINARY) $(CMD) \
		&& printf "$(GREEN)$(BOLD)OK$(RESET)  $(OUTDIR)/$(BINARY)\n" \
		|| (printf "$(RED)$(BOLD)FAIL$(RESET)  build failed\n"; exit 1)

install: ## Install kbatch to GOPATH/bin
	@printf "$(CYAN)Installing $(BINARY)...$(RESET)\n"
	@go install $(GOFLAGS) -ldflags '$(LDFLAGS)' $(CMD)
	@printf "$(GREEN)$(BOLD)OK$(RESET)  installed\n"

test: ## Run all tests (excluding archive)
	@printf "$(CYAN)Running tests...$(RESET)\n"
	@go test $(PACKAGES) \
		&& printf "$(GREEN)$(BOLD)PASS$(RESET)\n" \
		|| (printf "$(RED)$(BOLD)FAIL$(RESET)\n"; exit 1)

test-race: ## Run tests with race detector
	@printf "$(CYAN)Running tests with -race...$(RESET)\n"
	@go test -race -count=1 $(PACKAGES) \
		&& printf "$(GREEN)$(BOLD)PASS$(RESET)  no races detected\n" \
		|| (printf "$(RED)$(BOLD)FAIL$(RESET)  race detected\n"; exit 1)

test-fuzz: ## Run fuzz tests for $(FUZZ_TIME)
	@printf "$(CYAN)Fuzzing for $(FUZZ_TIME)...$(RESET)\n"
	@for pkg in $(PACKAGES); do \
		funcs=$$(go test -list 'Fuzz.*' $$pkg 2>/dev/null | grep '^Fuzz'); \
		for fn in $$funcs; do \
			printf "  %-50s " "$$pkg::$$fn"; \
			go test -fuzz=$$fn -fuzztime=$(FUZZ_TIME) $$pkg >/dev/null 2>&1 \
				&& printf "$(GREEN)ok$(RESET)\n" \
				|| printf "$(RED)fail$(RESET)\n"; \
		done; \
	done

lint: ## Run go vet on all packages
	@printf "$(CYAN)Linting...$(RESET)\n"
	@go vet $(PACKAGES) \
		&& printf "$(GREEN)$(BOLD)OK$(RESET)  no issues\n" \
		|| (printf "$(RED)$(BOLD)FAIL$(RESET)  vet found issues\n"; exit 1)

cover: ## Generate coverage report
	@mkdir -p $(OUTDIR)
	@printf "$(CYAN)Running coverage...$(RESET)\n"
	@go test -coverprofile=$(OUTDIR)/coverage.out $(PACKAGES) > /dev/null 2>&1
	@go tool cover -func=$(OUTDIR)/coverage.out | tail -1 | awk '{printf "$(BOLD)Coverage: %s$(RESET)\n", $$3}'
	@printf "  Report: $(OUTDIR)/coverage.out\n"

clean: ## Remove build artifacts
	@rm -rf $(OUTDIR)
	@rm -f coverage.out
	@printf "$(GREEN)$(BOLD)OK$(RESET)  clean\n"

## -------- Development --------

fmt: ## Format Go source files
	@printf "$(CYAN)Formatting...$(RESET)\n"
	@gofmt -w $(shell find . -name '*.go' -not -path './archive/*' -not -path './vendor/*')
	@printf "$(GREEN)$(BOLD)OK$(RESET)  formatted\n"

vet: lint ## Alias for lint

tidy: ## Tidy go.mod
	@go mod tidy
	@printf "$(GREEN)$(BOLD)OK$(RESET)  go.mod tidied\n"

## -------- Release --------

snapshot: ## Build release snapshot (goreleaser)
	@goreleaser release --snapshot --clean

build-playground: ## Build the kbatch-playground web server binary
	@mkdir -p $(OUTDIR)
	@printf "$(CYAN)Building $(PLAYGROUND)...$(RESET)\n"
	@go build $(GOFLAGS) -ldflags '$(LDFLAGS)' -o $(OUTDIR)/$(PLAYGROUND) ./cmd/kbatch-playground/ \
		&& printf "$(GREEN)$(BOLD)OK$(RESET)  $(OUTDIR)/$(PLAYGROUND)\n" \
		|| (printf "$(RED)$(BOLD)FAIL$(RESET)  playground build failed\n"; exit 1)

docker: ## Build Docker image
	@docker build -t $(BINARY):$(VERSION) -f Dockerfile .
	@printf "$(GREEN)$(BOLD)OK$(RESET)  $(BINARY):$(VERSION)\n"

## -------- Shortcuts --------

all: fmt vet test build ## Format, vet, test, and build

check: vet test-race lint ## CI check: vet + race + lint

## -------- Help --------

help: ## Show this help
	@printf "\n$(BOLD)kbatch$(RESET) - HPC Job Script Parser & Translator\n\n"
	@printf "$(BOLD)Usage:$(RESET)  make $(CYAN)<target>$(RESET)\n\n"
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ { \
		printf "  $(CYAN)%-14s$(RESET) %s\n", $$1, $$2 \
	}' $(MAKEFILE_LIST)
	@printf "\n"
