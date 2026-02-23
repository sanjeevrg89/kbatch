# External Integrations

**Analysis Date:** 2026-02-22

## APIs & External Services

**Cloud Providers:**
- **AWS EC2** - Compute instance management (`github.com/aws/aws-sdk-go-v2/service/ec2`)
- **AWS S3** - Object storage (`github.com/aws/aws-sdk-go-v2/service/s3`)
- **AWS SQS** - Queue service (`github.com/aws/aws-sdk-go-v2/service/sqs`)
- **Azure Compute** - Virtual machine management (`github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/compute/armcompute/v6`)
- **Azure Blob Storage** - Object storage (`github.com/Azure/azure-sdk-for-go/sdk/storage/azblob`)
- **Google Cloud Storage** - Object storage (`cloud.google.com/go/storage`)
- **Oracle Cloud Infrastructure** - Cloud services (`github.com/oracle/oci-go-sdk/v65`)

**Kubernetes Ecosystem:**
- **Kubernetes API Server** - Core cluster management
- **Kubeflow Training Operator** - ML training workflows (`github.com/kubeflow/training-operator`)
- **KubeRay Operator** - Ray cluster management (`github.com/ray-project/kuberay/ray-operator`)
- **Kueue** - Workload queueing (`sigs.k8s.io/kueue`)
- **Volcano** - Batch scheduling (`volcano.sh/apis`)
- **JobSet** - Job management (`sigs.k8s.io/jobset`)

## Data Storage

**Databases:**
- **PostgreSQL** - Primary database (`github.com/jackc/pgx/v5`)
  - Connection: Via pgx driver
  - Usage: User management, metrics storage, audit logs
- **Redis** - Caching layer (`github.com/go-redis/redis/v8`)
  - Connection: Redis client
  - Usage: Session management, job state caching

**File Storage:**
- Multi-cloud object storage (AWS S3, Azure Blob, GCS)
- Local filesystem support

**Caching:**
- Redis v8.11.5 - Distributed caching

## Authentication & Identity

**Auth Provider:**
- JWT tokens via `golang-jwt/jwt/v5` - Custom JWT implementation
- OAuth2 support via `golang.org/x/oauth2`

**Access Control:**
- Kubernetes RBAC for cluster access
- Service account-based authentication

## Monitoring & Observability

**Error Tracking:**
- Custom error handling integrated with logging

**Logs:**
- Logrus v1.9.3 - Structured logging
- OpenTelemetry - Distributed tracing
- Jaeger - Trace collection
- Prometheus - Metrics collection

**CI/CD & Deployment:**
- GitHub Actions (`.github/` directory present)
- Kubernetes manifests for deployment
- Docker containerization

## Environment Configuration

**Required env vars:**
- Cloud provider credentials (AWS_ACCESS_KEY, AZURE_CLIENT_ID, etc.)
- Database connection strings
- Kubernetes cluster configuration

**Secrets location:**
- Kubernetes Secrets for production
- Environment variables for development

## Webhooks & Callbacks

**Incoming:**
- Kubernetes webhook admission controller
- HTTP endpoints for job status callbacks

**Outgoing:**
- NATS messaging (`github.com/nats-io/nats.go`) - Event streaming
- SQS for job queueing
- Webhooks to external systems

## Message Queue

**NATS** - High-performance messaging
- Client: `github.com/nats-io/nats.go v1.48.0`
- Keys: `github.com/nats-io/nkeys v0.4.11`
- Usage: Job events, notifications, inter-service communication

## Distributed Coordination

**etcd v3** - Distributed key-value store
- Client: `go.etcd.io/etcd/client/v3`
- Usage: Cluster coordination, leader election, state management
- Integration: `pkg/consensus/etcd.go`, `pkg/quantumlink/sync/etcd_state_store.go`

## Job Schedulers

**Kubernetes Schedulers:**
- Kueue integration - Workload queueing
- Volcano integration - Batch job scheduling
- Support for multiple scheduler backends

**HPC Systems:**
- SLURM integration via `pkg/slurm`
- Custom scheduler components in `pkg/scheduler`

---

*Integration audit: 2026-02-22*
```