#!/bin/bash

# Quantum HPC Load Testing Script
# Tests API performance under load to validate monitoring and alerting

set -e

# Configuration
API_ENDPOINT="${API_ENDPOINT:-http://localhost:8080}"
CONCURRENT_USERS="${CONCURRENT_USERS:-100}"
DURATION="${DURATION:-600}"  # 10 minutes
RAMP_UP="${RAMP_UP:-60}"     # 1 minute ramp-up

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}Quantum HPC Load Testing${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo -e "API Endpoint: ${YELLOW}${API_ENDPOINT}${NC}"
echo -e "Concurrent Users: ${YELLOW}${CONCURRENT_USERS}${NC}"
echo -e "Duration: ${YELLOW}${DURATION}s${NC}"
echo -e "Ramp-up: ${YELLOW}${RAMP_UP}s${NC}"
echo ""

# Check if required tools are installed
command -v hey >/dev/null 2>&1 || {
    echo -e "${RED}Error: 'hey' is not installed. Install it with:${NC}"
    echo "  go install github.com/rakyll/hey@latest"
    exit 1
}

# Test 1: Health Check
echo -e "${GREEN}Test 1: Health Check${NC}"
curl -s "${API_ENDPOINT}/v1/health" | jq .
echo ""

# Test 2: API Latency Test (Baseline)
echo -e "${GREEN}Test 2: Baseline Latency Test${NC}"
hey -n 1000 -c 10 -q 10 "${API_ENDPOINT}/v1/health"
echo ""

# Test 3: Job Submission Load Test
echo -e "${GREEN}Test 3: Job Submission Load Test${NC}"
cat > /tmp/job_payload.json <<EOF
{
  "script": "#!/bin/bash\n#SBATCH --job-name=test\n#SBATCH --nodes=1\n#SBATCH --gpus-per-node=8\n#SBATCH --time=01:00:00\n\npython train.py",
  "name": "load-test-job"
}
EOF

# Gradually increase load
for load in 10 25 50 100 200; do
    echo -e "${YELLOW}Testing with ${load} concurrent users...${NC}"
    hey -n $((load * 10)) -c ${load} -m POST \
        -H "Content-Type: application/json" \
        -D /tmp/job_payload.json \
        "${API_ENDPOINT}/v1/jobs"

    echo "Sleeping 30s before next test..."
    sleep 30
done

echo ""

# Test 4: Job Listing Load Test
echo -e "${GREEN}Test 4: Job Listing Load Test${NC}"
hey -n 5000 -c ${CONCURRENT_USERS} -q 50 "${API_ENDPOINT}/v1/jobs"
echo ""

# Test 5: Pricing Query Load Test
echo -e "${GREEN}Test 5: Pricing Query Load Test${NC}"
hey -n 5000 -c ${CONCURRENT_USERS} -q 50 "${API_ENDPOINT}/v1/clouds/pricing?gpus=8&gpu_type=h100"
echo ""

# Test 6: Sustained Load Test
echo -e "${GREEN}Test 6: Sustained Load Test (${DURATION}s)${NC}"
hey -z ${DURATION}s -c ${CONCURRENT_USERS} -q 100 "${API_ENDPOINT}/v1/health"
echo ""

# Test 7: Spike Test
echo -e "${GREEN}Test 7: Spike Test${NC}"
echo "Normal load..."
hey -z 60s -c 50 -q 50 "${API_ENDPOINT}/v1/health" &
NORMAL_PID=$!

echo "Waiting 30s..."
sleep 30

echo "SPIKE! Increasing to 500 concurrent users..."
hey -z 30s -c 500 -q 500 "${API_ENDPOINT}/v1/health"

wait $NORMAL_PID
echo ""

# Test 8: Error Rate Test (intentionally trigger errors)
echo -e "${GREEN}Test 8: Error Rate Test${NC}"
hey -n 1000 -c 50 "${API_ENDPOINT}/v1/jobs/nonexistent-job-id"
echo ""

# Performance Targets
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}Performance Targets${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo "Expected Results:"
echo "  - P50 Latency: < 50ms"
echo "  - P95 Latency: < 200ms"
echo "  - P99 Latency: < 500ms"
echo "  - Error Rate: < 0.1%"
echo "  - Throughput: > 1000 req/s"
echo ""

# Monitoring Validation
echo -e "${GREEN}========================================${NC}"
echo -e "${GREEN}Monitoring Validation${NC}"
echo -e "${GREEN}========================================${NC}"
echo ""
echo "Check the following:"
echo "  1. Grafana dashboards show increased traffic"
echo "  2. Prometheus metrics are being collected"
echo "  3. Jaeger traces are being recorded"
echo "  4. Elasticsearch logs are being ingested"
echo "  5. No critical alerts fired (unless testing alert conditions)"
echo ""

# Check Prometheus metrics
echo -e "${YELLOW}Querying Prometheus metrics...${NC}"
if command -v curl >/dev/null 2>&1; then
    PROM_URL="http://localhost:9090"

    echo "Total API requests:"
    curl -s "${PROM_URL}/api/v1/query?query=sum(quantum_api_requests_total)" | jq -r '.data.result[0].value[1]'

    echo ""
    echo "API P99 latency:"
    curl -s "${PROM_URL}/api/v1/query?query=histogram_quantile(0.99,sum(rate(quantum_api_latency_seconds_bucket[5m]))by(le))" | jq -r '.data.result[0].value[1]'

    echo ""
    echo "Error rate:"
    curl -s "${PROM_URL}/api/v1/query?query=sum(rate(quantum_api_errors_total[5m]))" | jq -r '.data.result[0].value[1]'
fi

echo ""
echo -e "${GREEN}Load testing complete!${NC}"
echo ""
echo -e "${YELLOW}Next steps:${NC}"
echo "  1. Review Grafana dashboards at http://grafana.monitoring.svc.cluster.local"
echo "  2. Check Jaeger traces at http://jaeger-query.monitoring.svc.cluster.local:16686"
echo "  3. Query logs in Elasticsearch"
echo "  4. Verify all alerts are configured correctly"
echo ""
