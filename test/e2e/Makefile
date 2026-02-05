# QuantumHPC E2E Test Makefile
# Copyright 2025 QuantumHPC

.PHONY: help all test clean setup kind-create kind-delete kind-logs test-local test-kind test-cluster

# Variables
GO ?= go
GOFLAGS ?=
KUBECTL ?= kubectl
KIND ?= kind
HELM ?= helm
TIMEOUT ?= 30m
ARTIFACT_DIR ?= ./artifacts
KIND_CLUSTER_NAME ?= quantumhpc-e2e
KIND_KUBECONFIG ?= /tmp/kubeconfig-e2e
KIND_IMAGE ?= kindest/node:v1.29.0
KIND_NODES ?= 3

# Test configuration
TEST_TIMEOUT ?= 30m
TEST_PARALLEL ?= false
TEST_SKIP_CLEANUP ?= false
TEST_RUN ?= .
TEST_VERBOSE ?= false

# Color output
BLUE := \033[0;34m
GREEN := \033[0;32m
RED := \033[0;31m
YELLOW := \033[0;33m
NC := \033[0m

help: ## Show this help message
	@echo '$(BLUE)QuantumHPC E2E Test Targets:$(NC)'
	@echo ''
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  $(GREEN)%-20s$(NC) %s\n", $$1, $$2}'
	@echo ''

all: test ## Run all E2E tests

## Setup targets

setup: ## Setup test environment
	@echo '$(BLUE)Setting up test environment...$(NC)'
	@mkdir -p $(ARTIFACT_DIR)
	@echo '$(GREEN)Setup complete$(NC)'

kind-create: ## Create kind cluster for testing
	@echo '$(BLUE)Creating kind cluster...$(NC)'
	@$(KIND) create cluster \
		--name $(KIND_CLUSTER_NAME) \
		--kubeconfig $(KIND_KUBECONFIG) \
		--image $(KIND_IMAGE) \
		--config - <<EOF
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  image: $(KIND_IMAGE)
- role: worker
  image: $(KIND_IMAGE)
  replicas: $(shell echo $$($(KIND_NODES) - 1))
EOF
	@echo '$(GREEN)Kind cluster created$(NC)'
	@echo '$(BLUE)Waiting for cluster to be ready...$(NC)'
	@$(KUBECTL) --kubeconfig $(KIND_KUBECONFIG) wait --for=condition=ready nodes --all --timeout=5m
	@echo '$(GREEN)Cluster is ready$(NC)'

kind-delete: ## Delete kind cluster
	@echo '$(BLUE)Deleting kind cluster...$(NC)'
	@$(KIND) delete cluster --name $(KIND_CLUSTER_NAME) || true
	@echo '$(GREEN)Kind cluster deleted$(NC)'

kind-logs: ## Export logs from kind cluster
	@echo '$(BLUE)Exporting kind cluster logs...$(NC)'
	@$(KIND) export logs --name $(KIND_CLUSTER_NAME) $(ARTIFACT_DIR)/kind-logs
	@echo '$(GREEN)Logs exported to $(ARTIFACT_DIR)/kind-logs$(NC)'

## Test targets

test: test-local ## Run E2E tests (alias for test-local)

test-local: setup ## Run E2E tests against local cluster
	@echo '$(BLUE)Running E2E tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run=$(TEST_RUN) \
		-cluster-type=local \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR) \
		-skip-cleanup=$(TEST_SKIP_CLEANUP)
	@echo '$(GREEN)Tests completed$(NC)'

test-kind: kind-create ## Run E2E tests against kind cluster
	@echo '$(BLUE)Running E2E tests against kind cluster...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run=$(TEST_RUN) \
		-cluster-type=kind \
		-kubeconfig=$(KIND_KUBECONFIG) \
		-kind-image=$(KIND_IMAGE) \
		-kind-nodes=$(KIND_NODES) \
		-artifact-dir=$(ARTIFACT_DIR) \
		-skip-cleanup=$(TEST_SKIP_CLEANUP)
	@echo '$(GREEN)Tests completed$(NC)'

test-cluster: ## Run E2E tests against real cluster
	@echo '$(BLUE)Running E2E tests against cluster...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run=$(TEST_RUN) \
		-cluster-type=$(CLUSTER_TYPE) \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR) \
		-skip-cleanup=$(TEST_SKIP_CLEANUP)
	@echo '$(GREEN)Tests completed$(NC)'

test-job: ## Run job submission tests
	@echo '$(BLUE)Running job submission tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run='TestJobSubmissionSuite' \
		-run-job-tests=true \
		-run-scheduler-tests=false \
		-run-parser-tests=false \
		-run-translator-tests=false \
		-run-scaling-tests=false \
		-run-failover-tests=false \
		-run-performance-tests=false \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)

test-scheduler: ## Run scheduler tests
	@echo '$(BLUE)Running scheduler tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run='TestMultiSchedulerSuite' \
		-run-job-tests=false \
		-run-scheduler-tests=true \
		-run-parser-tests=false \
		-run-translator-tests=false \
		-run-scaling-tests=false \
		-run-failover-tests=false \
		-run-performance-tests=false \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)

test-parser: ## Run parser tests
	@echo '$(BLUE)Running parser tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run='TestParsersSuite' \
		-run-job-tests=false \
		-run-scheduler-tests=false \
		-run-parser-tests=true \
		-run-translator-tests=false \
		-run-scaling-tests=false \
		-run-failover-tests=false \
		-run-performance-tests=false \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)

test-translator: ## Run translator tests
	@echo '$(BLUE)Running translator tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run='TestTranslatorsSuite' \
		-run-job-tests=false \
		-run-scheduler-tests=false \
		-run-parser-tests=false \
		-run-translator-tests=true \
		-run-scaling-tests=false \
		-run-failover-tests=false \
		-run-performance-tests=false \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)

test-scaling: ## Run scaling tests
	@echo '$(BLUE)Running scaling tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run='TestScalingSuite' \
		-run-job-tests=false \
		-run-scheduler-tests=false \
		-run-parser-tests=false \
		-run-translator-tests=false \
		-run-scaling-tests=true \
		-run-failover-tests=false \
		-run-performance-tests=false \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)

test-failover: ## Run failover tests
	@echo '$(BLUE)Running failover tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run='TestFailoverSuite' \
		-run-job-tests=false \
		-run-scheduler-tests=false \
		-run-parser-tests=false \
		-run-translator-tests=false \
		-run-scaling-tests=false \
		-run-failover-tests=true \
		-run-performance-tests=false \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)

test-performance: ## Run performance tests
	@echo '$(BLUE)Running performance tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-run='TestPerformanceSuite' \
		-run-job-tests=false \
		-run-scheduler-tests=false \
		-run-parser-tests=false \
		-run-translator-tests=false \
		-run-scaling-tests=false \
		-run-failover-tests=false \
		-run-performance-tests=true \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)

test-verbose: ## Run tests with verbose output
	@echo '$(BLUE)Running tests with verbose output...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR) \
		-args=-test.v

test-short: ## Run short tests only
	@echo '$(BLUE)Running short tests...$(NC)'
	@$(GO) test -v -short ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)

## Cleanup targets

clean: ## Clean test artifacts
	@echo '$(BLUE)Cleaning test artifacts...$(NC)'
	@rm -rf $(ARTIFACT_DIR)
	@echo '$(GREEN)Cleanup complete$(NC)'

clean-all: clean kind-delete ## Clean everything including kind cluster

## Report targets

report: ## Generate test report
	@echo '$(BLUE)Generating test report...$(NC)'
	@if [ -f "$(ARTIFACT_DIR)/test-summary.txt" ]; then \
		cat $(ARTIFACT_DIR)/test-summary.txt; \
	else \
		echo "No test report found"; \
	fi

## CI/CD targets

ci-kind: kind-create test-kind kind-logs ## CI pipeline: create kind, run tests, collect logs
	@echo '$(GREEN)CI tests completed$(NC)'

ci-test: setup test-local ## CI pipeline: run tests without cluster setup
	@echo '$(GREEN)CI tests completed$(NC)'

## Development targets

dev-setup: setup kind-create ## Setup development environment
	@echo '$(BLUE)Installing dependencies...$(NC)'
	@$(GO) install sigs.k8s.io/kind@v0.22.0
	@$(GO) install k8s.io/kubectl@latest
	@echo '$(GREEN)Dev setup complete$(NC)'

dev-test: test-kind ## Run tests in development mode
	@$(MAKE) kind-delete

dev-restart: kind-delete kind-create ## Restart kind cluster

## Utility targets

check-tools: ## Check if required tools are installed
	@echo '$(BLUE)Checking required tools...$(NC)'
	@command -v $(GO) >/dev/null 2>&1 || { echo '$(RED)Go not installed$(NC)'; exit 1; }
	@command -v $(KUBECTL) >/dev/null 2>&1 || { echo '$(YELLOW)kubectl not installed$(NC)'; }
	@command -v $(KIND) >/dev/null 2>&1 || { echo '$(YELLOW)kind not installed$(NC)'; }
	@echo '$(GREEN)Tool check complete$(NC)'

install-tools: ## Install required tools
	@echo '$(BLUE)Installing tools...$(NC)'
	@$(GO) install sigs.k8s.io/kind@v0.22.0
	@$(GO) install k8s.io/kubectl@latest
	@echo '$(GREEN)Tools installed$(NC)'

show-cluster: ## Show cluster info
	@echo '$(BLUE)Cluster information:$(NC)'
	@$(KUBECTL) cluster-info
	@echo ''
	@echo '$(BLUE)Nodes:$(NC)'
	@$(KUBECTL) get nodes
	@echo ''
	@echo '$(BLUE)Namespaces:$(NC)'
	@$(KUBECTL) get ns

show-pods: ## Show pods in test namespace
	@echo '$(BLUE)Pods in test namespace:$(NC)'
	@$(KUBECTL) get pods -n quantumhpc-e2e -o wide || echo "No test namespace found"

## Coverage targets

test-coverage: ## Run tests with coverage
	@echo '$(BLUE)Running tests with coverage...$(NC)'
	@$(GO) test -v -coverprofile=$(ARTIFACT_DIR)/coverage.out ./test/e2e/... \
		-timeout=$(TEST_TIMEOUT) \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)
	@$(GO) tool cover -html=$(ARTIFACT_DIR)/coverage.out -o $(ARTIFACT_DIR)/coverage.html
	@echo '$(GREEN)Coverage report: $(ARTIFACT_DIR)/coverage.html$(NC)'

## Benchmark targets

benchmark: ## Run benchmark tests
	@echo '$(BLUE)Running benchmarks...$(NC)'
	@$(GO) test -bench=. -benchmem ./test/e2e/... \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR) \
		| tee $(ARTIFACT_DIR)/benchmark.txt

## Stress test targets

stress: ## Run stress tests
	@echo '$(BLUE)Running stress tests...$(NC)'
	@$(GO) test -v ./test/e2e/... \
		-timeout=1h \
		-run='TestPerformanceSuite' \
		-run-performance-tests=true \
		-kubeconfig=$(KUBECONFIG) \
		-artifact-dir=$(ARTIFACT_DIR)
