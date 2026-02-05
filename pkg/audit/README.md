# QuantumHPC Audit Logging System

A comprehensive, production-ready audit logging system for QuantumHPC with support for high throughput, immutable logs, tamper evidence, and SIEM integration.

## Features

### Core Capabilities

- **Immutable Logs**: Append-only storage with no delete operations
- **Tamper Evidence**: Hash chain linking each event to the previous one
- **High Throughput**: 10,000+ events/second with batch processing
- **Low Latency**: < 1ms overhead for synchronous logging
- **Compliance Ready**: SOC2, HIPAA compliant with configurable retention policies

### Event Types

- **Job Events**: submit, start, complete, fail, cancel, resume, suspend, resize
- **User Events**: login, logout, create, delete, update
- **Permission Events**: role changes, permission updates
- **Security Events**: auth failures, security alerts, violations
- **Kubernetes Events**: pod lifecycle, service changes, secret access
- **API Events**: all HTTP requests with full context
- **Compliance Events**: audits, reports, violations

## Architecture

```
┌─────────────────┐    ┌──────────────────┐    ┌─────────────────┐
│   Applications  │───▶│  Audit Middleware │───▶│  Audit Logger   │
└─────────────────┘    └──────────────────┘    └─────────────────┘
                                                           │
                                                           ▼
┌─────────────────┐    ┌──────────────────┐    ┌─────────────────┐
│ K8s Watcher     │───▶│  Event Buffer    │───▶│   Storage Layer │
└─────────────────┘    └──────────────────┘    └─────────────────┘
                                                           │
                         ┌─────────────────┐               │
                         │   SIEM Forwarder │◀──────────────┘
                         └─────────────────┘
                                   │
                                   ▼
                         ┌─────────────────┐
                         │  Elasticsearch  │
                         │     Splunk      │
                         │   CloudWatch    │
                         │    Fluentd      │
                         └─────────────────┘
```

## Installation

### Go Module

```go
import "github.com/quantumhpc/quantumhpc/pkg/audit"
```

### Kubernetes Deployment

```bash
kubectl apply -f k8s/audit/deployment.yaml
kubectl apply -f k8s/audit/configmap.yaml
kubectl apply -f k8s/audit/prometheus.yaml
```

## Usage

### Basic Setup

```go
package main

import (
    "context"
    "github.com/quantumhpc/quantumhpc/pkg/audit"
    "go.uber.org/zap"
)

func main() {
    // Create logger
    zapLogger, _ := zap.NewProduction()

    // Configure audit logger
    config := &audit.Config{
        Outputs:       []audit.OutputType{audit.OutputTypeDatabase},
        DatabaseConfig: &audit.DatabaseConfig{
            Host:     "localhost",
            Port:     5432,
            Database: "audit_logs",
            User:     "audit_user",
            Password: "secret",
        },
        BufferSize:      10000,
        BatchSize:       100,
        FlushInterval:   5 * time.Second,
        EnableHashChain: true,
        Immutable:       true,
        ClusterID:       "production-cluster",
    }

    // Create storage
    storage, err := audit.NewPostgreSQLStorage(config.DatabaseConfig, zapLogger)
    if err != nil {
        panic(err)
    }

    // Create audit logger
    logger, err := audit.NewAuditLogger(config, storage)
    if err != nil {
        panic(err)
    }
    defer logger.Close()

    // Log events
    event := &audit.AuditEvent{
        EventType:   audit.JobSubmit,
        Severity:    audit.SeverityInfo,
        Result:      audit.ResultSuccess,
        UserID:      "user-123",
        Username:    "john.doe",
        ResourceID:  "job-456",
        ResourceType: "job",
        Message:     "Job submitted successfully",
    }

    err = logger.LogEvent(context.Background(), event)
    if err != nil {
        panic(err)
    }
}
```

### HTTP Middleware

```go
import (
    "net/http"
    "github.com/quantumhpc/quantumhpc/pkg/audit"
)

func setupServer(auditLogger *audit.AuditLogger) *http.Server {
    // Create middleware
    middleware := audit.NewMiddleware(auditLogger, zapLogger)

    // Wrap your handler
    handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Your handler logic
    })

    wrappedHandler := middleware.Handler(handler)

    return &http.Server{
        Handler: wrappedHandler,
        Addr:    ":8080",
    }
}
```

### Kubernetes Event Watching

```go
import "github.com/quantumhpc/quantumhpc/pkg/audit"

// Configure Kubernetes watcher
k8sConfig := &audit.K8sAuditConfig{
    Namespaces:     []string{"default", "production"},
    WatchPods:      true,
    WatchServices:  true,
    WatchSecrets:   true,
    WatchEvents:    true,
    RetryInterval:  30 * time.Second,
    ClusterID:      "my-cluster",
}

watcher, err := audit.NewKubernetesWatcher(k8sConfig, auditLogger, zapLogger)
if err != nil {
    panic(err)
}

// Start watching
if err := watcher.Start(); err != nil {
    panic(err)
}
defer watcher.Stop()
```

### SIEM Integration

```go
import "github.com/quantumhpc/quantumhpc/pkg/audit"

// Configure SIEM integration
siemConfig := &audit.SIEMConfig{
    Format:    audit.SIEMFormatElasticsearch,
    Endpoint:  "http://elasticsearch:9200",
    Index:     "quantumhpc-audit",
    Token:     "your-token",
    BatchSize: 100,
    Timeout:   30 * time.Second,
}

siem, err := audit.NewSIEMIntegration(siemConfig, zapLogger)
if err != nil {
    panic(err)
}
defer siem.Close()

// Send event to SIEM
event := &audit.AuditEvent{...}
err = siem.SendEvent(context.Background(), event)
```

### Querying Audit Logs

```go
// Query with filters
filter := audit.AuditFilter{
    StartTime: &timeStart,
    EndTime:   &timeEnd,
    EventTypes: []audit.EventType{
        audit.JobSubmit,
        audit.JobCancel,
    },
    UserIDs:    []string{"user-123"},
    Severities: []audit.EventSeverity{
        audit.SeverityError,
        audit.SeverityCritical,
    },
    Limit: 100,
}

options := audit.AuditQueryOptions{
    Filter:         filter,
    OrderBy:        "timestamp",
    OrderDirection: "DESC",
    IncludeDetails: true,
}

events, err := logger.Query(context.Background(), options)
```

### Statistics

```go
// Get statistics
filter := audit.AuditFilter{
    StartTime: &timeStart,
    EndTime:   &timeEnd,
}

stats, err := logger.Stats(context.Background(), filter)
if err != nil {
    panic(err)
}

fmt.Printf("Total events: %d\n", stats.TotalEvents)
fmt.Printf("Events by type: %v\n", stats.EventsByType)
fmt.Printf("Events by severity: %v\n", stats.EventsBySeverity)
```

### Export Audit Logs

```go
// Export to JSON
options := audit.ExportOptions{
    Format:        audit.ExportFormatJSON,
    Filter:        filter,
    IncludeHashes: true,
    Compress:      true,
    Encrypt:       false,
}

err := storage.Export(context.Background(), options, "/tmp/audit-export.json")
```

## Configuration

### Retention Policies

```yaml
policies:
  - name: "standard-retention"
    description: "Standard 90-day retention"
    retention_period: "2160h"  # 90 days
    event_types:
      - "job.submit"
      - "api.call"
    compliance_mode: false

  - name: "compliance-retention"
    description: "7-year retention for compliance"
    retention_period: "61320h"  # 7 years
    event_types:
      - "compliance.audit"
      - "data.export"
    compliance_mode: true
```

### Performance Tuning

```go
config := &audit.Config{
    // Buffer size for async logging (default: 10000)
    BufferSize: 10000,

    // Batch size for storage operations (default: 100)
    BatchSize: 100,

    // Flush interval for batches (default: 5s)
    FlushInterval: 5 * time.Second,

    // Maximum retries for failed operations (default: 3)
    MaxRetries: 3,
}
```

## Security Features

### Hash Chain

Each event is cryptographically linked to the previous one:

```
Event[N].Hash = SHA256(Event[N].Data)
Event[N].PrevHash = Event[N-1].Hash
```

This creates an immutable chain where any modification is detectable.

### Signature Support

Events can be signed for additional verification:

```go
config.SigningKey = "/path/to/signing.key"
```

### Immutable Storage

Once written, events cannot be modified or deleted (compliance mode).

## Monitoring

### Prometheus Metrics

The audit system exposes the following metrics:

- `audit_log_events_logged_total`: Total events logged
- `audit_log_events_failed_total`: Total events failed
- `audit_log_latency_seconds`: Event logging latency
- `audit_log_storage_bytes`: Storage usage
- `audit_log_storage_capacity_bytes`: Storage capacity

### Grafana Dashboard

Import the provided dashboard for monitoring:

```bash
kubectl apply -f k8s/audit/prometheus.yaml
```

### Alerts

The system includes pre-configured alerts for:

- High error rate
- Storage near full
- Collector down
- High latency
- Security violation spikes

## Compliance

### SOC2

- Immutable logs with hash chains
- Configurable retention policies (7+ years)
- Complete audit trail of all actions
- Regular export capabilities

### HIPAA

- Protected health information (PHI) access logging
- 7-year retention for PHI-related events
- Tamper-evident storage
- Regular compliance reports

## Performance Benchmarks

Based on testing with PostgreSQL backend:

- **Throughput**: 10,000+ events/second
- **Latency**: < 1ms for async logging
- **Batch Size**: 100 events optimal
- **Buffer Size**: 10,000 events recommended

## Testing

Run tests:

```bash
# Unit tests
go test ./pkg/audit/...

# With coverage
go test -cover ./pkg/audit/...

# Benchmarks
go test -bench=. ./pkg/audit/...
```

## Production Checklist

- [ ] Configure retention policies
- [ ] Enable hash chains for tamper evidence
- [ ] Set up SIEM integration
- [ ] Configure Prometheus alerts
- [ ] Verify storage capacity
- [ ] Test backup/restore procedures
- [ ] Review compliance requirements
- [ ] Set up log rotation
- [ ] Configure security policies
- [ ] Document access procedures

## Troubleshooting

### High Latency

- Increase batch size
- Check database connection pool
- Verify network latency to database

### Low Throughput

- Increase buffer size
- Use async logging
- Check for blocking operations

### Storage Full

- Review retention policies
- Implement archiving
- Increase storage capacity

## Contributing

Please see CONTRIBUTING.md for guidelines.

## License

Copyright 2024 QuantumHPC. All rights reserved.
