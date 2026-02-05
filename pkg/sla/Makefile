# Makefile for SLA Package

.PHONY: test test-verbose test-coverage benchmark lint clean build

# Test targets
test:
	go test -v ./...

test-verbose:
	go test -v ./... -run .

test-coverage:
	go test -v ./... -cover -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report generated: coverage.html"

test-race:
	go test -v ./... -race

benchmark:
	go test -v ./... -bench=. -benchmem

# Linting
lint:
	golangci-lint run ./...

fmt:
	go fmt ./...

# Build
build:
	go build -v ./...

clean:
	go clean ./...
	rm -f coverage.out coverage.html

# Run example
run-example:
	cd ../../examples/sla && go run main.go

# Docker targets
docker-build:
	docker build -t quantumhpc/sla-monitor:latest -f ../../deploy/Dockerfile.sla ../../

docker-push:
	docker push quantumhpc/sla-monitor:latest

# All
all: fmt lint test-coverage build

# Help
help:
	@echo "Available targets:"
	@echo "  test           - Run tests"
	@echo "  test-verbose   - Run tests with verbose output"
	@echo "  test-coverage  - Run tests with coverage report"
	@echo "  test-race      - Run tests with race detection"
	@echo "  benchmark      - Run benchmarks"
	@echo "  lint           - Run linter"
	@echo "  fmt            - Format code"
	@echo "  build          - Build package"
	@echo "  clean          - Clean build artifacts"
	@echo "  run-example    - Run the example"
	@echo "  all            - Run fmt, lint, test-coverage, and build"
	@echo "  help           - Show this help message"
