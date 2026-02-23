# Codebase Concerns

**Analysis Date:** 2026-02-22

## Tech Debt

**RBAC System Incomplete:**
- Issue: PostgreSQL store interface has 18 placeholder methods returning "not implemented" errors
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/rbac/store.go`
- Impact: Authentication and authorization system is non-functional
- Fix approach: Implement proper SQL queries with PostgreSQL connection pooling and transaction support

**State Store Persistence:**
- Issue: InMemoryStateStore has TODO comments for actual persistence implementation
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/quantumlink/sync/state_store.go`
- Impact: State is lost on restart, no durability for job mappings
- Fix approach: Implement disk persistence with proper serialization and error handling

**Slurm Client Interface:**
- Issue: Admission controller has empty SlurmClient interface with TODO comments
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/quantumlink/admission/controller.go`
- Impact: Cannot interact with Slurm clusters or submit jobs
- Fix approach: Implement full Slurm API client with proper error handling and retries

## Known Bugs

**Mock ACL and Quota Data:**
- Issue: State store returns hardcoded mock data for ACL and quota lookups
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/quantumlink/sync/state_store.go`
- Symptoms: All users appear to have 100 GPU quota with no real enforcement
- Trigger: Any call to GetPartitionACL or GetUserQuota
- Workaround: None - affects policy enforcement

**Hardcoded NCCL Debug Mode:**
- Issue: NCCL_DEBUG environment variables hardcoded to "INFO" across multiple translation modules
- Files: Multiple translation files including `pkg/translate/kubeflow.go`, `pkg/translate/ray.go`, `pkg/translate/pytorch.go`
- Symptoms: Always verbose logging regardless of configuration
- Trigger: Any GPU job submission

## Security Considerations

**Empty ACL Implementation:**
- Risk: All users access to all partitions due to wildcard ACLs
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/quantumlink/sync/state_store.go`
- Current mitigation: None
- Recommendations: Implement proper ACL lookup from database

**JWT Validation Incomplete:**
- Risk: API authentication may not be properly validating tokens
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/quantumlink/api/server.go`
- Current mitigation: TODO comments indicate placeholder implementation
- Recommendations: Implement proper JWT validation with audience and issuer checking

**Origin Checking Incomplete:**
- Risk: CORS origin validation may not be properly implemented
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/api/handlers.go`
- Current mitigation: Returns true for all origins
- Recommendations: Implement proper origin whitelist validation

## Performance Bottlenecks

**In-Memory State Store:**
- Problem: No persistence, all data lost on restart
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/quantumlink/sync/state_store.go`
- Cause: TODO comment indicates persistence not implemented
- Improvement path: Implement disk persistence with periodic snapshots

**Large Scheduler Files:**
- Problem: 2,199 line kueue.go file indicates complex monolithic implementation
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/scheduler/kueue.go`
- Cause: Single large implementation file
- Improvement path: Break into smaller modules with clear responsibilities

## Fragile Areas

**Meta Scheduler Implementation:**
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/meta/scheduler.go`
- Why fragile: Multiple TODO comments for core scheduler functionality
- Safe modification: Minimal - may break entire scheduling system
- Test coverage: Limited - only 2 TODO implementations in test files

**Admission Controller Dependencies:**
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/quantumlink/admission/controller.go`
- Why fragile: 18 TODO comments indicating missing core components
- Safe modification: High risk - many interfaces are empty/placeholder
- Test coverage: TODO comments indicate tests not implemented

## Scaling Limits

**In-Memory Storage:**
- Current capacity: Limited by available system memory
- Limit: State loss on restart, no clustering support
- Scaling path: Implement distributed state store with replication

**Mock Quota System:**
- Current capacity: Hardcoded 100 GPUs per user
- Limit: No real quota enforcement
- Scaling path: Implement actual quota calculation and tracking

## Dependencies at Risk

**Cloud Provider Implementations:**
- Risk: Multiple TODO comments in cloud provider code
- Impact: Cannot submit jobs to cloud platforms
- Migration plan: Implement missing cloud SDK integrations

**Slurm Integration:**
- Risk: Empty interface implementations
- Impact: Cannot manage HPC workloads
- Migration plan: Implement full Slurm API client

## Missing Critical Features

**Policy Engine:**
- Problem: Core admission decisions based on incomplete data
- Blocks: Proper resource allocation and quota enforcement
- Files: Multiple admission controller files with TODOs

**Job Preemption:**
- Problem: TODO comments indicate preemption not implemented
- Blocks: Advanced scheduling scenarios
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/scheduler/advanced.go`

**NUMA and NVLink Resolution:**
- Problem: TODO comments for NUMA and NVLink discovery
- Blocks: Optimal GPU job placement
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/quantumlink/admission/controller.go`

## Test Coverage Gaps

**Oracle Client Tests:**
- What's not tested: 11 TODO comments indicate no real tests
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/oracle/client_test.go`
- Risk: Cloud provider functionality untested
- Priority: High

**Multi-Kueue Router Tests:**
- What's not tested: 2 TODO comments for critical routing logic
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/controllers/multikueue_router.go`
- Risk: Cloud routing may fail silently
- Priority: High

**Scheduler Tests:**
- What's not tested: Intelligent scheduler and preemption logic
- Files: `/Users/lifeiscrazy/Documents/quantumhpc/pkg/scheduler/advanced/intelligent_scheduler.go`
- Risk: Advanced scheduling features may not work
- Priority: Medium

---

*Concerns audit: 2026-02-22*