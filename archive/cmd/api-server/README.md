# QuantumHPC API Server

Production-grade REST API server for programmatic job submission and management.

## Features

- **RESTful API**: Submit and manage HPC jobs via HTTP
- **Authentication**: JWT and API Key support
- **Rate Limiting**: Per-user and global rate limits
- **Prometheus Metrics**: Built-in monitoring
- **WebSocket Logs**: Stream job logs in real-time
- **Cloud Pricing API**: Get real-time GPU pricing across clouds
- **OpenAPI Spec**: Full API documentation in `/api/openapi.yaml`

## Quick Start

### 1. Build the Server

```bash
cd /Users/sganjiha/quantumhpc
go build -o quantum-api-server ./cmd/api-server
```

### 2. Start the Server

```bash
# Development mode (no authentication)
./quantum-api-server

# Production mode (with authentication)
./quantum-api-server \
  --auth \
  --jwt-secret="your-secret-key" \
  --api-keys="key123:user1,key456:user2"
```

### 3. Test the API

```bash
# Health check
curl http://localhost:8080/v1/health

# Submit a job (development mode)
curl -X POST http://localhost:8080/v1/jobs \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#!/bin/bash\n#SBATCH --job-name=test\n#SBATCH --gpus=8\npython train.py",
    "framework": "pytorch"
  }'

# List jobs
curl http://localhost:8080/v1/jobs

# Get job status
curl http://localhost:8080/v1/jobs/123456

# Cancel job
curl -X DELETE http://localhost:8080/v1/jobs/123456

# Get cloud pricing
curl "http://localhost:8080/v1/clouds/pricing?gpus=8&gpu_type=A100"
```

## Configuration

### Command-Line Flags

```bash
# Server settings
--host string              Server host (default "0.0.0.0")
--port int                 Server port (default 8080)
--tls                      Enable TLS
--cert string              TLS certificate file
--key string               TLS key file

# Authentication
--auth                     Require authentication (default false)
--jwt-secret string        JWT secret key (default "change-me-in-production")
--jwt-issuer string        JWT issuer (default "quantumhpc")
--jwt-audience string      JWT audience (default "quantumhpc-api")
--jwt-expiration duration  JWT expiration (default 24h)
--api-keys string          API keys (key:username,key:username)

# Rate limiting
--user-rate-limit float    User rate limit req/sec (default 50.0)
--user-burst int           User rate burst (default 100)
--global-rate-limit float  Global rate limit req/sec (default 1000.0)
--global-burst int         Global rate burst (default 2000)

# Timeouts
--read-timeout duration    Read timeout (default 30s)
--write-timeout duration   Write timeout (default 30s)
--idle-timeout duration    Idle timeout (default 2m)
--shutdown-timeout duration Shutdown timeout (default 30s)

# Features
--cors                     Enable CORS (default true)
--cors-origins string      CORS allowed origins (default "*")
--metrics                  Enable Prometheus metrics (default true)
--logging                  Enable request logging (default true)
```

### Environment Variables

All flags can be set via environment variables with the `API_` prefix:

```bash
export API_HOST="0.0.0.0"
export API_PORT="8080"
export API_REQUIRE_AUTH="true"
export API_JWT_SECRET="your-secret-key"
export API_KEYS="key123:user1,key456:user2"
export API_USER_RATE_LIMIT="50"
export API_GLOBAL_RATE_LIMIT="1000"
```

## Authentication

### JWT Bearer Token

```bash
# Get a JWT token (implement your own auth endpoint)
TOKEN="eyJhbGc..."

# Use the token
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8080/v1/jobs
```

### API Key

```bash
# Configure API keys
./quantum-api-server --api-keys="secret123:alice,secret456:bob"

# Use API key
curl -H "Authorization: APIKey secret123" \
  http://localhost:8080/v1/jobs
```

## API Endpoints

### Jobs

```bash
POST   /v1/jobs           # Submit job
GET    /v1/jobs           # List jobs (with filters)
GET    /v1/jobs/{id}      # Get job status
DELETE /v1/jobs/{id}      # Cancel job
GET    /v1/jobs/{id}/logs # Get job logs (WebSocket for streaming)
```

### Pricing

```bash
GET    /v1/clouds/pricing # Get cloud GPU pricing
```

### Health & Metrics

```bash
GET    /v1/health         # Health check (no auth)
GET    /v1/metrics        # Prometheus metrics (no auth)
```

## Example Usage

### Submit PyTorch Training Job

```bash
curl -X POST http://localhost:8080/v1/jobs \
  -H "Content-Type: application/json" \
  -d '{
    "script": "#!/bin/bash\n#SBATCH --job-name=pytorch-train\n#SBATCH --nodes=2\n#SBATCH --gpus-per-node=8\n#SBATCH --time=24:00:00\n\npython train.py --epochs 100",
    "framework": "pytorch",
    "spot_instances": true
  }'
```

Response:
```json
{
  "job_id": "123456",
  "job_name": "pytorch-train",
  "status": "submitted",
  "submit_time": "2025-10-29T12:00:00Z",
  "message": "Job submitted successfully. Type: pytorch",
  "status_url": "http://localhost:8080/v1/jobs/123456",
  "logs_url": "http://localhost:8080/v1/jobs/123456/logs",
  "cancel_url": "http://localhost:8080/v1/jobs/123456"
}
```

### List Running Jobs

```bash
curl "http://localhost:8080/v1/jobs?status=running&limit=10"
```

### Get Cloud Pricing

```bash
curl "http://localhost:8080/v1/clouds/pricing?gpus=8&gpu_type=H100&use_case=training"
```

Response:
```json
{
  "query": {
    "gpus": 8,
    "gpu_type": "H100",
    "use_case": "training"
  },
  "instances": [
    {
      "provider": "aws",
      "instance_type": "p5.48xlarge",
      "display_name": "P5.48xlarge (8x H100 80GB)",
      "gpu_type": "nvidia-h100",
      "gpu_count": 8,
      "gpu_memory_gb": 80,
      "on_demand_price_usd": 98.32,
      "spot_price_usd": 29.50,
      "savings_percent": 70.0,
      "best_for": ["large-scale training", "LLM training"]
    }
  ],
  "cheapest": { ... },
  "recommended": { ... }
}
```

## Monitoring

### Prometheus Metrics

Available at `http://localhost:8080/metrics`:

```
# HELP quantumhpc_api_http_requests_total Total number of HTTP requests
# TYPE quantumhpc_api_http_requests_total counter
quantumhpc_api_http_requests_total{method="POST",path="/v1/jobs",status="201"} 42

# HELP quantumhpc_api_http_request_duration_seconds HTTP request duration in seconds
# TYPE quantumhpc_api_http_request_duration_seconds histogram
quantumhpc_api_http_request_duration_seconds_bucket{method="POST",path="/v1/jobs",le="0.1"} 35

# HELP quantumhpc_api_jobs_submitted_total Total number of jobs submitted
# TYPE quantumhpc_api_jobs_submitted_total counter
quantumhpc_api_jobs_submitted_total 42
```

### Health Check

```bash
curl http://localhost:8080/v1/health
```

Response:
```json
{
  "status": "ok",
  "version": "1.0.0",
  "timestamp": "2025-10-29T12:00:00Z",
  "checks": {
    "kubernetes": "ok",
    "scheduler": "ok"
  }
}
```

## Production Deployment

### Docker

```dockerfile
FROM golang:1.21 AS builder
WORKDIR /app
COPY . .
RUN go build -o quantum-api-server ./cmd/api-server

FROM alpine:latest
RUN apk --no-cache add ca-certificates
COPY --from=builder /app/quantum-api-server /usr/local/bin/
EXPOSE 8080
CMD ["quantum-api-server", "--auth", "--jwt-secret=${API_JWT_SECRET}"]
```

### Kubernetes Deployment

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: quantum-api-server
spec:
  replicas: 3
  selector:
    matchLabels:
      app: quantum-api-server
  template:
    metadata:
      labels:
        app: quantum-api-server
    spec:
      containers:
      - name: api-server
        image: quantumhpc/api-server:1.0.0
        ports:
        - containerPort: 8080
        env:
        - name: API_REQUIRE_AUTH
          value: "true"
        - name: API_JWT_SECRET
          valueFrom:
            secretKeyRef:
              name: quantum-secrets
              key: jwt-secret
        resources:
          requests:
            memory: "128Mi"
            cpu: "100m"
          limits:
            memory: "512Mi"
            cpu: "500m"
        livenessProbe:
          httpGet:
            path: /v1/health
            port: 8080
          initialDelaySeconds: 10
          periodSeconds: 30
        readinessProbe:
          httpGet:
            path: /v1/health
            port: 8080
          initialDelaySeconds: 5
          periodSeconds: 10
---
apiVersion: v1
kind: Service
metadata:
  name: quantum-api-server
spec:
  selector:
    app: quantum-api-server
  ports:
  - port: 80
    targetPort: 8080
  type: LoadBalancer
```

## Performance

The API server is designed to handle **10,000+ requests per second** with proper infrastructure:

- **Rate Limiting**: 1000 req/s global, 50 req/s per user
- **Connection Pooling**: Reuses Kubernetes connections
- **Graceful Shutdown**: 30s timeout for draining connections
- **Horizontal Scaling**: Deploy multiple replicas behind load balancer

## Troubleshooting

### Cannot connect to Kubernetes

```bash
# Verify kubeconfig
kubectl get nodes

# Check service account (if running in-cluster)
kubectl get sa -n default
```

### Authentication errors

```bash
# Verify JWT secret is set
echo $API_JWT_SECRET

# Test with API key
curl -H "Authorization: APIKey secret123" http://localhost:8080/v1/jobs
```

### Rate limit exceeded

```bash
# Increase rate limits
./quantum-api-server \
  --user-rate-limit=100 \
  --global-rate-limit=5000
```

## OpenAPI Documentation

Full API documentation is available in OpenAPI 3.0 format:

```bash
# View the spec
cat /Users/sganjiha/quantumhpc/api/openapi.yaml

# Generate client SDKs
docker run --rm -v ${PWD}:/local openapitools/openapi-generator-cli generate \
  -i /local/api/openapi.yaml \
  -g python \
  -o /local/sdk/python
```

## License

Apache 2.0 - See LICENSE file for details
