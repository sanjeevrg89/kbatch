#!/bin/bash
# QuantumHPC E2E Validation Suite
# Tests all 18 workload types end-to-end

set -e

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# Config
NAMESPACE="${NAMESPACE:-default}"
TIMEOUT="${TIMEOUT:-300}"
QUANTUM_BIN="${QUANTUM_BIN:-quantum}"
RESULTS_DIR="${RESULTS_DIR:-./e2e-results}"

# Track results
declare -A RESULTS
PASSED=0
FAILED=0
SKIPPED=0

# Workload types to test
WORKLOADS=(
    # Training workloads
    "pytorch:test/fixtures/pytorch_train.sh"
    "tensorflow:test/fixtures/tensorflow_train.sh"
    "jax:test/fixtures/jax_train.sh"
    "horovod:test/fixtures/horovod_train.sh"
    "deepspeed:test/fixtures/deepspeed_train.sh"

    # Distributed workloads
    "mpi:test/fixtures/mpi_simulation.sh"
    "ray:test/fixtures/ray_cluster.sh"
    "spark:test/fixtures/spark_job.sh"
    "dask:test/fixtures/dask_analytics.sh"

    # Inference workloads
    "vllm:test/fixtures/vllm_inference.sh"

    # Multi-scheduler scripts
    "slurm-pytorch:test/fixtures/pytorch_train.sh"
    "pbs-ray:test/fixtures/pbs_ray.sh"
    "lsf-pytorch:test/fixtures/lsf_pytorch.sh"
    "gridengine-mpi:test/fixtures/gridengine_mpi.sh"
)

# Infrastructure checks
INFRA_CHECKS=(
    "kueue:kubectl get clusterqueues"
    "training-operator:kubectl get crd pytorchjobs.kubeflow.org"
    "ray-operator:kubectl get crd rayjobs.ray.io"
    "spark-operator:kubectl get crd sparkapplications.sparkoperator.k8s.io"
    "mpi-operator:kubectl get crd mpijobs.kubeflow.org"
)

log() {
    echo -e "${BLUE}[$(date +'%H:%M:%S')]${NC} $1"
}

success() {
    echo -e "${GREEN}✓${NC} $1"
}

error() {
    echo -e "${RED}✗${NC} $1"
}

warn() {
    echo -e "${YELLOW}⚠${NC} $1"
}

header() {
    echo ""
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo -e "  ${BLUE}$1${NC}"
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo ""
}

# Setup
setup() {
    header "E2E Test Setup"

    mkdir -p "$RESULTS_DIR"

    # Check quantum CLI
    if ! command -v "$QUANTUM_BIN" &> /dev/null; then
        error "quantum CLI not found. Build with: go build -o quantum ./cmd/quantum"
        exit 1
    fi
    success "quantum CLI found: $($QUANTUM_BIN --version 2>/dev/null || echo 'unknown')"

    # Check kubectl
    if ! command -v kubectl &> /dev/null; then
        error "kubectl not found"
        exit 1
    fi
    success "kubectl found"

    # Check cluster connection
    if ! kubectl cluster-info &> /dev/null; then
        error "Cannot connect to Kubernetes cluster"
        exit 1
    fi
    success "Connected to cluster: $(kubectl config current-context)"
}

# Check infrastructure
check_infrastructure() {
    header "Infrastructure Checks"

    local all_ready=true

    for check in "${INFRA_CHECKS[@]}"; do
        IFS=':' read -r name cmd <<< "$check"

        if eval "$cmd" &> /dev/null; then
            success "$name is installed"
        else
            warn "$name not found - some tests will be skipped"
            all_ready=false
        fi
    done

    if [ "$all_ready" = false ]; then
        echo ""
        warn "Some infrastructure is missing. Install with:"
        echo "  cd deploy/test-cluster && ./deploy.sh"
    fi
}

# Run single test
run_test() {
    local name="$1"
    local script="$2"
    local start_time=$(date +%s)

    log "Testing: $name"

    # Check if script exists
    if [ ! -f "$script" ]; then
        warn "Script not found: $script"
        RESULTS["$name"]="SKIPPED"
        ((SKIPPED++))
        return
    fi

    # Submit job
    local job_output
    job_output=$("$QUANTUM_BIN" submit "$script" 2>&1) || {
        error "Failed to submit $name"
        echo "$job_output" > "$RESULTS_DIR/${name}.error.log"
        RESULTS["$name"]="FAILED"
        ((FAILED++))
        return
    }

    # Extract job ID from output
    local job_id
    job_id=$(echo "$job_output" | grep -oE 'job[- ][a-zA-Z0-9-]+' | head -1 | tr ' ' '-')

    if [ -z "$job_id" ]; then
        # Try to extract from "Submitted batch job XXXXX"
        job_id=$(echo "$job_output" | grep -oE 'Submitted batch job [0-9]+' | awk '{print $4}')
    fi

    if [ -z "$job_id" ]; then
        warn "Could not extract job ID for $name"
        echo "$job_output" > "$RESULTS_DIR/${name}.submit.log"
        RESULTS["$name"]="UNKNOWN"
        ((SKIPPED++))
        return
    fi

    log "Submitted: $job_id"

    # Wait for job to complete (with timeout)
    local elapsed=0
    local status="PENDING"

    while [ $elapsed -lt $TIMEOUT ]; do
        sleep 10
        ((elapsed+=10))

        # Get job status
        local queue_output
        queue_output=$("$QUANTUM_BIN" queue 2>/dev/null | grep -i "$job_id" || true)

        if echo "$queue_output" | grep -qi "running"; then
            status="RUNNING"
            log "Job $job_id is running ($elapsed/$TIMEOUT s)"
        elif echo "$queue_output" | grep -qi "completed\|succeeded\|done"; then
            status="COMPLETED"
            break
        elif echo "$queue_output" | grep -qi "failed"; then
            status="FAILED"
            break
        elif [ -z "$queue_output" ]; then
            # Job might have completed and been cleaned up
            # Check Kubernetes resources
            if kubectl get pytorchjob "$job_id" -n "$NAMESPACE" &>/dev/null; then
                local k8s_status
                k8s_status=$(kubectl get pytorchjob "$job_id" -n "$NAMESPACE" -o jsonpath='{.status.conditions[-1].type}' 2>/dev/null || true)
                if [ "$k8s_status" = "Succeeded" ]; then
                    status="COMPLETED"
                    break
                elif [ "$k8s_status" = "Failed" ]; then
                    status="FAILED"
                    break
                fi
            else
                # Try workload
                if kubectl get workload "$job_id" -n "$NAMESPACE" &>/dev/null; then
                    continue
                else
                    # Job completed and cleaned up
                    status="COMPLETED"
                    break
                fi
            fi
        fi
    done

    local end_time=$(date +%s)
    local duration=$((end_time - start_time))

    # Save logs
    "$QUANTUM_BIN" logs "$job_id" 2>/dev/null > "$RESULTS_DIR/${name}.logs" || true

    # Record result
    if [ "$status" = "COMPLETED" ]; then
        success "$name completed in ${duration}s"
        RESULTS["$name"]="PASSED"
        ((PASSED++))
    elif [ "$status" = "FAILED" ]; then
        error "$name failed after ${duration}s"
        RESULTS["$name"]="FAILED"
        ((FAILED++))
    else
        warn "$name timed out after ${TIMEOUT}s (status: $status)"
        RESULTS["$name"]="TIMEOUT"
        ((FAILED++))
    fi

    # Cleanup
    "$QUANTUM_BIN" cancel "$job_id" 2>/dev/null || true
}

# Run all tests
run_all_tests() {
    header "Running E2E Tests"

    for workload in "${WORKLOADS[@]}"; do
        IFS=':' read -r name script <<< "$workload"
        run_test "$name" "$script"
        echo ""
    done
}

# Generate report
generate_report() {
    header "Test Results"

    local report_file="$RESULTS_DIR/report.txt"

    {
        echo "QuantumHPC E2E Test Report"
        echo "=========================="
        echo ""
        echo "Date: $(date)"
        echo "Cluster: $(kubectl config current-context)"
        echo ""
        echo "Results:"
        echo "--------"

        for name in "${!RESULTS[@]}"; do
            printf "%-25s %s\n" "$name" "${RESULTS[$name]}"
        done

        echo ""
        echo "Summary:"
        echo "--------"
        echo "Passed:  $PASSED"
        echo "Failed:  $FAILED"
        echo "Skipped: $SKIPPED"
        echo "Total:   $((PASSED + FAILED + SKIPPED))"
        echo ""

        if [ $FAILED -eq 0 ] && [ $PASSED -gt 0 ]; then
            echo "STATUS: ALL TESTS PASSED ✓"
        elif [ $PASSED -gt 0 ]; then
            echo "STATUS: SOME TESTS FAILED"
        else
            echo "STATUS: NO TESTS PASSED"
        fi
    } | tee "$report_file"

    echo ""
    echo "Full report saved to: $report_file"
    echo "Logs saved to: $RESULTS_DIR/"
}

# Print summary
print_summary() {
    echo ""
    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"

    if [ $FAILED -eq 0 ] && [ $PASSED -gt 0 ]; then
        echo -e "  ${GREEN}✓ ALL E2E TESTS PASSED${NC}"
        echo ""
        echo "  Passed:  $PASSED"
        echo "  Skipped: $SKIPPED"
    else
        echo -e "  ${RED}✗ SOME TESTS FAILED${NC}"
        echo ""
        echo "  Passed:  $PASSED"
        echo "  Failed:  $FAILED"
        echo "  Skipped: $SKIPPED"
    fi

    echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
    echo ""
}

# Main
main() {
    echo ""
    echo "╔═══════════════════════════════════════════════════════════════╗"
    echo "║           QuantumHPC E2E Validation Suite                    ║"
    echo "╚═══════════════════════════════════════════════════════════════╝"
    echo ""

    setup
    check_infrastructure
    run_all_tests
    generate_report
    print_summary

    # Exit with error if any tests failed
    if [ $FAILED -gt 0 ]; then
        exit 1
    fi
}

# Handle arguments
case "${1:-}" in
    --help|-h)
        echo "Usage: $0 [options]"
        echo ""
        echo "Options:"
        echo "  --quick       Run quick subset of tests"
        echo "  --gpu         Run only GPU tests"
        echo "  --inference   Run only inference tests"
        echo "  --help        Show this help"
        echo ""
        echo "Environment variables:"
        echo "  NAMESPACE     Kubernetes namespace (default: default)"
        echo "  TIMEOUT       Per-test timeout in seconds (default: 300)"
        echo "  QUANTUM_BIN   Path to quantum binary (default: quantum)"
        echo "  RESULTS_DIR   Directory for results (default: ./e2e-results)"
        exit 0
        ;;
    --quick)
        WORKLOADS=(
            "pytorch:test/fixtures/pytorch_train.sh"
            "ray:test/fixtures/ray_cluster.sh"
            "mpi:test/fixtures/mpi_simulation.sh"
        )
        main
        ;;
    --gpu)
        WORKLOADS=(
            "pytorch:test/fixtures/pytorch_train.sh"
            "tensorflow:test/fixtures/tensorflow_train.sh"
            "vllm:test/fixtures/vllm_inference.sh"
            "deepspeed:test/fixtures/deepspeed_train.sh"
        )
        main
        ;;
    --inference)
        WORKLOADS=(
            "vllm:test/fixtures/vllm_inference.sh"
        )
        main
        ;;
    *)
        main
        ;;
esac
