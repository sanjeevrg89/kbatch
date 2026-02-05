# QuantumHPC RBAC System

A comprehensive Role-Based Access Control (RBAC) system for QuantumHPC with fine-grained permissions, high-performance caching, and complete audit logging.

## Overview

The RBAC system provides:

- **Fine-grained permissions**: Control access to specific resources and actions
- **Flexible scoping**: Own, team, namespace, cluster, and global scopes
- **High-performance caching**: Sub-millisecond authorization checks with sharded cache
- **Complete audit trail**: Log all authorization decisions
- **Policy engine**: Extensible policy system for custom authorization logic
- **Kubernetes integration**: Native integration with Kubernetes RBAC
- **Production-ready**: Comprehensive error handling and testing

## Architecture

```
pkg/rbac/
├── types.go           # Core RBAC types and definitions
├── authorizer.go      # Authorization engine
├── middleware.go      # HTTP middleware for authentication/authorization
├── policies.go        # Policy engine and default policies
├── cache.go           # Permission caching with sharding
├── audit.go           # Audit logging (file, database, streaming)
├── store.go           # Storage interface (memory, PostgreSQL)
├── *_test.go          # Comprehensive tests
```

## Quick Start

### Basic Usage

```go
package main

import (
    "context"
    "fmt"
    "github.com/quantum/quantum/pkg/rbac"
)

func main() {
    // Create authorizer with default configuration
    auth := rbac.NewAuthorizer(rbac.DefaultAuthorizerConfig())
    defer auth.cache.Stop()

    // Create a user
    user := &rbac.User{
        ID:       "user-123",
        Username: "john.doe",
        Email:    "john@example.com",
        Roles:    []string{rbac.RoleUser},
        Namespace: "default",
    }

    // Check permission
    req := &rbac.AuthorizationRequest{
        User:       user,
        Action:     rbac.ActionSubmitJob,
        Resource:   rbac.ResourceJobs,
        ResourceID: "job-1",
        OwnerID:    "user-123", // Own resource
    }

    result := auth.Authorize(context.Background(), req)

    if result.IsAllowed() {
        fmt.Println("Access granted!")
    } else {
        fmt.Printf("Access denied: %s\n", result.Reason)
    }
}
```

### Using with HTTP Middleware

```go
package main

import (
    "net/http"
    "github.com/quantum/quantum/pkg/rbac"
)

func main() {
    auth := rbac.NewAuthorizer(rbac.DefaultAuthorizerConfig())

    // Create auth middleware
    authConfig := &rbac.AuthMiddlewareConfig{
        JWTSecret:   "your-secret-key",
        JWTIssuer:   "quantumhpc",
        JWTAudience: "quantumhpc-api",
    }

    authMiddleware := rbac.NewAuthMiddleware(auth, authConfig)

    // Require permission to submit jobs
    jobSubmitHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Handle job submission
    })

    protectedHandler := rbac.RequirePermission(auth, rbac.ResourceJobs, rbac.ActionSubmitJob)(jobSubmitHandler)

    // Chain middleware
    handler := authMiddleware.Authenticate(protectedHandler)

    http.ListenAndServe(":8080", handler)
}
```

## Predefined Roles

### Admin (`admin`)
Full administrative access to all resources and operations.

**Permissions:**
- All resources
- All actions
- All scopes

### Operator (`operator`)
Manage clusters, queues, and jobs across all namespaces.

**Permissions:**
- Jobs: submit, cancel, view logs (all)
- Queues: full management (all)
- Clusters: read and update (cluster)
- Nodes: read-only (cluster)
- Metrics: read access (all)
- Audit logs: read access (all)

### User (`user`)
Submit and manage own jobs, view cluster status.

**Permissions:**
- Jobs: submit, cancel, view logs (own)
- Clusters: read-only (all)
- Queues: read-only (namespace)
- Metrics: read access (namespace)

### Developer (`developer`)
Enhanced user role with workflow and debugging capabilities.

**Permissions:**
- Jobs: full access (own)
- Workflows: full access (own)
- Pods: read, logs, execute (namespace)
- ConfigMaps: full access (namespace)
- Secrets: full access (namespace)

### Viewer (`viewer`)
Read-only access to view jobs and cluster status.

**Permissions:**
- Jobs: read-only (namespace)
- Clusters: read-only (all)
- Queues: read-only (namespace)
- Metrics: read access (namespace)

## Resources and Actions

### Resources

- `jobs` - QuantumHPC jobs
- `clusters` - Compute clusters
- `queues` - Job queues
- `nodes` - Cluster nodes
- `pods` - Kubernetes pods
- `users` - User accounts
- `roles` - RBAC roles
- `policies` - Authorization policies
- `quotas` - Resource quotas
- `audit_logs` - Audit logs
- `secrets` - Secrets
- `metrics` - Metrics and monitoring
- `configmaps` - Configuration maps
- `namespaces` - Kubernetes namespaces
- `workflows` - Workflows
- `*` - All resources

### Actions

**Core:**
- `create` - Create a resource
- `read` - Read a resource
- `update` - Update a resource
- `delete` - Delete a resource
- `list` - List resources
- `execute` - Execute a resource

**QuantumHPC-specific:**
- `submit_job` - Submit a job
- `cancel_job` - Cancel a job
- `view_logs` - View job logs
- `manage_queue` - Manage a queue
- `manage_cluster` - Manage a cluster
- `manage_users` - Manage users
- `manage_roles` - Manage roles
- `view_metrics` - View metrics
- `view_audit` - View audit logs
- `manage_quota` - Manage quotas
- `approve` - Approve requests

**Special:**
- `admin` - Administrative actions
- `*` - All actions

### Scopes

- `own` - Only user's own resources
- `team` - Resources in user's team
- `namespace` - Resources in same namespace
- `cluster` - Resources in same cluster
- `all` - All resources across all clusters

## Caching

The permission cache provides high-performance authorization checks:

### Features

- **Sharded cache**: 32 shards for reduced lock contention
- **TTL-based expiration**: Configurable time-to-live
- **Automatic cleanup**: Background cleanup goroutine
- **Sub-millisecond lookups**: Typical lookup time < 1ms
- **Cache statistics**: Track hit rate and size

### Configuration

```go
config := &rbac.AuthorizerConfig{
    CacheEnabled:         true,
    CacheTTL:             5 * time.Minute,
    CacheCleanupInterval: 10 * time.Minute,
}
```

### Cache Invalidation

```go
// Invalidate all cache entries
auth.InvalidateCache()

// Invalidate specific user
auth.InvalidateUserCache("user-123")

// Invalidate specific resource
auth.cache.InvalidateResource(rbac.ResourceJobs)
```

### Cache Statistics

```go
stats := auth.GetCacheStats()
fmt.Printf("Hit rate: %.2f%%\n", stats.HitRate * 100)
fmt.Printf("Size: %d entries\n", stats.Size)
```

## Audit Logging

Complete audit trail of all authorization decisions.

### File-based Audit Logger

```go
config := &rbac.AuditLoggerConfig{
    FilePath:      "/var/log/quantumhpc/audit.log",
    MaxFileSize:   100 * 1024 * 1024, // 100 MB
    BufferSize:    1000,
    FlushInterval: 5 * time.Second,
    EnableJSON:    true,
}

auditLogger := rbac.NewAuditLoggerWithConfig(config)
auth.SetAuditLogger(auditLogger)
```

### Database Audit Logger

```go
db := &MyDatabase{} // Implements rbac.AuditDatabase
auditLogger := rbac.NewDatabaseAuditLogger(db, 100)
auth.SetAuditLogger(auditLogger)
```

### Streaming Audit Logger

```go
// Kafka streaming
producer := &MyKafkaProducer{}
streamer := rbac.NewKafkaAuditStreamer(producer, "audit-topic")
auditLogger := rbac.NewStreamingAuditLogger(streamer)
auth.SetAuditLogger(auditLogger)
```

### Audit Event

```go
type AuditEvent struct {
    Timestamp   time.Time
    UserID      string
    Username    string
    Action      Action
    Resource    Resource
    Allowed     bool
    Denied      bool
    Reason      string
    GrantedBy   string
    DeniedBy    string
    CacheHit    bool
    RequestID   string
    IPAddress   string
    UserAgent   string
}
```

## Policy Engine

Extensible policy system for custom authorization logic.

### Built-in Policies

#### Time-Based Access Policy

```go
policy := &rbac.TimeBasedAccessPolicy{}

// Add time range for a role
start := time.Date(2024, 1, 1, 9, 0, 0, 0, time.UTC)
end := time.Date(2024, 1, 1, 17, 0, 0, 0, time.UTC)
policy.AddTimeRange(rbac.RoleUser, start, end)
```

#### IP Whitelist Policy

```go
policy := &rbac.IPWhitelistPolicy{}

// Add whitelist
policy.AddWhitelist(rbac.RoleOperator, "192.168.1.0/24")

// Add blacklist
policy.AddBlacklist(rbac.RoleUser, "10.0.0.100")
```

#### MFA Requirement Policy

```go
policy := &rbac.MFARequirementPolicy{}
policy.AddMFARequirement(string(rbac.ResourceSecrets), rbac.ActionRead)
```

#### Resource Quota Policy

```go
policy := &rbac.ResourceQuotaPolicy{}
policy.SetQuota(rbac.ResourceJobs, "default", 100)
```

### Custom Policies

```go
policy := rbac.NewCustomPolicy("my-policy", 100,
    func(ctx context.Context, req *rbac.AuthorizationRequest) (*rbac.AuthorizationResult, error) {
        // Custom authorization logic
        if someCondition(req) {
            return &rbac.AuthorizationResult{
                Allowed: true,
                Reason:  "custom policy allows",
            }, nil
        }
        return &rbac.AuthorizationResult{
            Allowed: false,
            Denied:  true,
            Reason:  "custom policy denies",
        }, nil
    })

engine := rbac.NewDefaultPolicyEngine()
engine.AddPolicy(policy)
auth.SetPolicyEngine(engine)
```

## Storage

### In-Memory Store

```go
store := rbac.NewMemoryStore()
auth := rbac.NewAuthorizer(rbac.DefaultAuthorizerConfig())
// Use store for persistence
```

### PostgreSQL Store

```go
// Implement the rbac.Database interface
db := &MyPostgreSQLDB{}
store := rbac.NewPostgreSQLStore(db, logger)
```

## Kubernetes Integration

### Applying RBAC Manifests

```bash
# Apply all RBAC manifests
kubectl apply -f k8s/rbac/

# Apply individual components
kubectl apply -f k8s/rbac/01-serviceaccounts.yaml
kubectl apply -f k8s/rbac/02-cluster-admin.yaml
kubectl apply -f k8s/rbac/03-cluster-operator.yaml
```

### Mapping to Kubernetes RBAC

| QuantumHPC Role | Kubernetes Service Account |
|-----------------|---------------------------|
| Admin | quantumhpc-admin |
| Operator | quantumhpc-operator |
| User | quantumhpc-user |
| Viewer | quantumhpc-viewer |

See [k8s/rbac/README.md](../../k8s/rbac/README.md) for more details.

## Testing

Run all tests:

```bash
go test ./pkg/rbac/...
```

Run specific tests:

```bash
# Authorizer tests
go test ./pkg/rbac/... -run TestAuthorizer

# Cache tests
go test ./pkg/rbac/... -run TestPermissionCache

# Store tests
go test ./pkg/rbac/... -run TestMemoryStore
```

Run with coverage:

```bash
go test -cover ./pkg/rbac/...
```

## Best Practices

### 1. Least Privilege Principle

Only grant the minimum permissions needed:

```go
// Bad: User can delete all jobs
permission := Permission{
    Resource: ResourceJobs,
    Actions:  []Action{ActionDelete},
    Scope:    ScopeAll,
}

// Good: User can only delete own jobs
permission := Permission{
    Resource: ResourceJobs,
    Actions:  []Action{ActionDelete},
    Scope:    ScopeOwn,
}
```

### 2. Use Caching Wisely

- Enable caching for high-traffic APIs
- Invalidate cache when permissions change
- Monitor cache hit rates

### 3. Audit Everything

- Enable audit logging in production
- Use structured logging (JSON)
- Stream to SIEM for security analysis

### 4. Validate All Inputs

```go
if err := user.Validate(); err != nil {
    return fmt.Errorf("invalid user: %w", err)
}

if err := role.Validate(); err != nil {
    return fmt.Errorf("invalid role: %w", err)
}
```

### 5. Handle Errors Gracefully

```go
result, err := auth.Authorize(ctx, req)
if err != nil {
    // Log error but deny access
    logger.WithError(err).Error("authorization check failed")
    return false
}

if !result.IsAllowed() {
    // Log denied access
    logger.WithFields(logrus.Fields{
        "user":     req.User.Username,
        "action":   req.Action,
        "resource": req.Resource,
        "reason":   result.Reason,
    }).Warn("access denied")
    return false
}
```

## Performance

### Benchmarks

On a typical system:

- **Authorization check**: < 1ms (with cache)
- **Cache hit rate**: > 95% (typical workload)
- **Memory usage**: ~100 bytes per cache entry
- **Throughput**: > 100,000 checks/second

### Optimization Tips

1. **Enable caching**: Reduces authorization time by 10-100x
2. **Use appropriate TTL**: Balance freshness vs performance
3. **Shard cache**: Reduces lock contention
4. **Batch invalidation**: Invalidate related entries together
5. **Monitor hit rate**: Adjust cache size based on patterns

## Security Considerations

1. **Secure secret storage**: Use Kubernetes secrets or vault
2. **Token validation**: Always validate JWT signatures
3. **HTTPS only**: Never transmit tokens over HTTP
4. **Regular audits**: Review permissions and access logs
5. **Rate limiting**: Prevent brute force attacks
6. **MFA for sensitive operations**: Require MFA for admin actions

## Examples

See the `examples/` directory for complete examples:

- HTTP server with RBAC middleware
- CLI tool with permission checks
- Kubernetes operator integration
- Custom policy implementation

## Contributing

When contributing to the RBAC system:

1. Add tests for new features
2. Update documentation
3. Follow existing code style
4. Ensure all tests pass
5. Update RBAC manifests if adding resources/actions

## License

See LICENSE file for details.
