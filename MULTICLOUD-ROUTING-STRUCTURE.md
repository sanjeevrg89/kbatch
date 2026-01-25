# Multi-Cloud Routing Implementation Structure

## Overview
This document describes the file structure created for multi-cloud routing logic that intelligently routes jobs across CoreWeave (performance), Oracle (cost), and GKE Autopilot (enterprise compliance).

## Created Files

### 1. Core Routing Logic

#### `/Users/sganjiha/quantumhpc/pkg/orchestration/routing.go`
- **Purpose**: Implements cloud selection algorithm
- **Key Components**:
  - `CloudSelector` - Main routing logic class
  - `CloudRoutingDecision` - Routing decision result
  - `SelectCloud()` - Main decision tree function
  - Helper functions for different routing strategies
- **Decision Tree**:
  1. User override (preferred_cloud)
  2. Large multi-node (4+ nodes, 8+ GPUs) → CoreWeave (InfiniBand)
  3. Cost optimization flag → Oracle (76% cheaper)
  4. Compliance required → GCP (enterprise certifications)
  5. Single-node → Oracle (cheapest)
  6. Default → CoreWeave (best performance)

#### `/Users/sganjiha/quantumhpc/pkg/orchestration/routing_test.go`
- **Purpose**: Test routing logic
- **Test Cases**:
  - Large multi-node workloads
  - Single-node cost optimization
  - Compliance requirements
  - Default selection
  - User preference override
  - Cost estimation
  - Performance estimation

### 2. Cloud Clients

#### `/Users/sganjiha/quantumhpc/pkg/cloud/oracle/client.go`
- **Purpose**: Oracle Cloud Infrastructure (OCI) client
- **Methods**:
  - `NewClient()` - Initialize OCI client
  - `DeployJob()` - Deploy job to OKE cluster
  - `GetJobStatus()` - Get job status from OKE
  - `DeleteJob()` - Delete job from OKE
  - `GetClusterInfo()` - Get OKE cluster information
- **Dependencies**:
  - TODO: `github.com/oracle/oci-go-sdk/v65/containerengine`
  - TODO: K8s client-go for OKE

#### `/Users/sganjiha/quantumhpc/pkg/cloud/oracle/client_test.go`
- **Purpose**: Tests for Oracle client
- **Test Cases**:
  - Client initialization
  - Config validation
  - Default values
  - Job deployment (placeholder)
  - Job status retrieval (placeholder)

#### `/Users/sganjiha/quantumhpc/pkg/cloud/gcp/client.go`
- **Purpose**: Google Cloud Platform (GCP) client for GKE
- **Methods**:
  - `NewClient()` - Initialize GCP client
  - `DeployJob()` - Deploy job to GKE cluster
  - `GetJobStatus()` - Get job status from GKE
  - `DeleteJob()` - Delete job from GKE
  - `GetClusterInfo()` - Get GKE cluster information
- **Dependencies**:
  - TODO: `google.golang.org/api/container/v1`
  - TODO: K8s client-go for GKE

#### `/Users/sganjiha/quantumhpc/pkg/cloud/gcp/client_test.go`
- **Purpose**: Tests for GCP client
- **Test Cases**:
  - Client initialization
  - Config validation
  - Default values
  - Job deployment (placeholder)
  - Job status retrieval (placeholder)

### 3. Controller Extensions

#### `/Users/sganjiha/quantumhpc/pkg/orchestration/controller_multicloud.go`
- **Purpose**: Extends base controller with multi-cloud routing
- **Key Components**:
  - `MultiCloudController` - Extended controller
  - `processJobWithRouting()` - Main job processing with routing
  - `deployToCloud()` - Cloud-specific deployment
  - `ReconcileMultiCloud()` - Main reconciliation loop
- **Flow**:
  1. Parse job script
  2. Select optimal cloud using CloudSelector
  3. Record routing decision to database
  4. Translate to K8s CRD
  5. Deploy to selected cloud
  6. Update job status

#### `/Users/sganjiha/quantumhpc/pkg/orchestration/controller_multicloud_test.go`
- **Purpose**: Tests for multi-cloud controller
- **Mocks**:
  - `MockOracleClient` - Mock Oracle operations
  - `MockGCPClient` - Mock GCP operations
- **Test Cases**:
  - Deploy to each cloud
  - Invalid cloud provider
  - Job processing with routing
  - Cloud selection logic

### 4. Status Sync Extensions

#### `/Users/sganjiha/quantumhpc/pkg/orchestration/status_sync_multicloud.go`
- **Purpose**: Extends status sync for multi-cloud
- **Key Components**:
  - `MultiCloudStatusSyncController` - Extended status sync
  - `syncJobStatusMultiCloud()` - Cloud-aware status sync
  - `syncJobsMultiCloud()` - Batch sync across clouds
- **Flow**:
  1. Get running jobs from database
  2. Determine cloud provider per job
  3. Query appropriate cloud client
  4. Map K8s status to common status
  5. Update database

### 5. Database Schema & Operations

#### `/Users/sganjiha/quantumhpc/infrastructure/database/migrations/005_add_multicloud_routing.sql`
- **Purpose**: Database schema for multi-cloud routing
- **Changes to `jobs` table**:
  - `preferred_cloud` VARCHAR(50) - User preference
  - `optimize_for` VARCHAR(50) - 'cost' or 'performance'
  - `compliance_required` BOOLEAN - Compliance requirement flag
  - `routing_reason` TEXT - Why cloud was selected
  - `routing_score` DECIMAL(5,2) - Routing confidence score
- **New table `cloud_routing_history`**:
  - Tracks all routing decisions
  - Records factors considered
  - Stores alternatives
  - Captures outcomes for ML optimization
- **New view `cloud_routing_analytics`**:
  - Aggregated routing metrics by cloud
  - Accuracy tracking
  - Cost and performance validation

#### `/Users/sganjiha/quantumhpc/pkg/db/routing.go`
- **Purpose**: Database operations for cloud routing
- **Key Components**:
  - `CloudRoutingHistory` - Routing record struct
  - `RoutingRepository` - Database operations
  - `RecordRoutingDecision()` - Save routing decision
  - `UpdateRoutingOutcome()` - Update with actual results
  - `GetRoutingHistory()` - Retrieve routing history
  - `GetRoutingAnalytics()` - Get aggregated analytics

### 6. CLI Enhancements

#### `/Users/sganjiha/quantumhpc/cmd/quantum/multicloud_flags.go`
- **Purpose**: CLI flags for cloud routing
- **Flags**:
  - `--cloud` - Preferred cloud (coreweave, oracle, gcp)
  - `--optimize` - Optimization strategy (performance, cost)
  - `--compliance` - Requires compliance certifications
- **Functions**:
  - `initMultiCloudFlags()` - Add flags to submit command
  - `getCloudRoutingPreferences()` - Extract flag values
  - `validateCloudFlags()` - Validate flag values
  - `printCloudRoutingInfo()` - Display routing info

## Usage Examples

### CLI Usage

```bash
# Route to specific cloud
quantum submit train.sh --cloud=oracle

# Optimize for cost
quantum submit train.sh --optimize=cost

# Require compliance certifications
quantum submit train.sh --compliance

# Combine flags
quantum submit train.sh --cloud=gcp --compliance
```

### Routing Decision Flow

```
User submits job
       ↓
Parse job script
       ↓
Extract requirements (nodes, GPUs, memory)
       ↓
Check user preferences (--cloud, --optimize, --compliance)
       ↓
Run routing algorithm:
  1. User override?          → Use preferred cloud
  2. Large multi-node?       → CoreWeave (InfiniBand)
  3. Cost optimization?      → Oracle (cheapest)
  4. Compliance required?    → GCP (certifications)
  5. Single-node?            → Oracle (cost)
  6. Default                 → CoreWeave (performance)
       ↓
Record routing decision to database
       ↓
Deploy to selected cloud
       ↓
Monitor status via cloud-specific client
       ↓
Update routing outcome when complete
```

## Integration Points

### Existing Code Integration

1. **Controller**: `pkg/orchestration/controller.go`
   - Extend with `MultiCloudController`
   - Replace `processJob()` with `processJobWithRouting()`

2. **Status Sync**: `pkg/orchestration/status_sync.go`
   - Extend with `MultiCloudStatusSyncController`
   - Use cloud-aware status sync

3. **CLI**: `cmd/quantum/main.go`
   - Add `initMultiCloudFlags(submitCmd)` in `init()`
   - Call `validateCloudFlags()` in `submitJob()`
   - Pass routing preferences to job creation

4. **Database**: `pkg/db/jobs.go`
   - Add routing fields to `Job` struct
   - Update queries to include routing fields

## TODO: Implementation Steps

### Phase 1: Database Setup
- [x] Create migration file
- [x] Add routing fields to jobs table
- [x] Create routing history table
- [ ] Run migration on database
- [ ] Update Job struct with new fields

### Phase 2: Cloud Clients
- [x] Create Oracle client structure
- [x] Create GCP client structure
- [ ] Implement OCI SDK integration
- [ ] Implement GCP SDK integration
- [ ] Implement K8s client creation
- [ ] Test connectivity to OKE/GKE

### Phase 3: Routing Logic
- [x] Create routing algorithm structure
- [ ] Implement cloud selection logic
- [ ] Add cost estimation
- [ ] Add performance estimation
- [ ] Test routing decisions
- [ ] Add routing analytics

### Phase 4: Controller Integration
- [x] Create multi-cloud controller
- [x] Create multi-cloud status sync
- [ ] Integrate with base controller
- [ ] Add cloud client initialization
- [ ] Test end-to-end flow
- [ ] Add error handling

### Phase 5: CLI Integration
- [x] Create multi-cloud flags
- [ ] Add flags to submit command
- [ ] Update submitJob function
- [ ] Add validation
- [ ] Test CLI workflow

### Phase 6: Testing & Validation
- [ ] Unit tests for routing logic
- [ ] Integration tests for controllers
- [ ] End-to-end tests across clouds
- [ ] Performance benchmarks
- [ ] Cost validation

## Architecture Diagram

```
┌─────────────────────────────────────┐
│   USER (CLI with cloud flags)       │
│   --cloud=oracle --optimize=cost    │
└─────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────┐
│   PARSER (HPC script parsing)       │
│   Extract: nodes, GPUs, memory      │
└─────────────────────────────────────┘
                 ↓
┌─────────────────────────────────────┐
│   CLOUD SELECTOR (routing.go)       │
│   Decision tree + algorithms        │
└─────────────────────────────────────┘
                 ↓
        ┌────────┴─────────┐
        ↓                   ↓
┌─────────────┐    ┌─────────────┐
│  ROUTING    │    │  ROUTING    │
│  DECISION   │    │  HISTORY DB │
└─────────────┘    └─────────────┘
        ↓
┌─────────────────────────────────────┐
│   MULTI-CLOUD CONTROLLER            │
│   Route to: CoreWeave/Oracle/GCP    │
└─────────────────────────────────────┘
        ↓
┌───────┴────────┬──────────┬─────────┐
│ CoreWeave     │  Oracle  │   GCP   │
│ Client        │  Client  │  Client │
└───────────────┴──────────┴─────────┘
        ↓
┌─────────────────────────────────────┐
│   STATUS SYNC (multi-cloud)         │
│   Poll all 3 clouds for status      │
└─────────────────────────────────────┘
        ↓
┌─────────────────────────────────────┐
│   DATABASE (routing analytics)      │
│   Track outcomes, improve decisions │
└─────────────────────────────────────┘
```

## Success Criteria

- [ ] Jobs can be routed to CoreWeave, Oracle, or GCP
- [ ] Status sync works across all 3 clouds
- [ ] Routing decisions are recorded and tracked
- [ ] CLI supports cloud selection flags
- [ ] All tests pass
- [ ] Documentation is complete

## Notes

- All files contain skeleton code with TODO comments
- Actual implementation requires cloud SDK integration
- Database migration needs to be run before use
- Tests are placeholders for future implementation
- Integration with existing controller is needed

## Next Steps

1. Run database migration
2. Implement Oracle and GCP client methods
3. Implement routing algorithm in `routing.go`
4. Integrate multi-cloud controller with main application
5. Add CLI flags to submit command
6. Write comprehensive tests
7. Document cloud-specific setup (credentials, clusters)

---

**Created**: 2025-10-30
**Status**: File structure complete, implementation pending
**Files Created**: 11 new files
