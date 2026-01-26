// Package quota provides runtime quota enforcement for multi-tenant resource management
// Supports hierarchical quotas, burst limits, and fair-share scheduling
package quota

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ResourceType defines the types of resources that can be quota-limited
type ResourceType string

const (
	ResourceTypeCPU      ResourceType = "cpu"         // CPU cores
	ResourceTypeMemory   ResourceType = "memory"      // Memory in bytes
	ResourceTypeGPU      ResourceType = "gpu"         // GPU count
	ResourceTypeGPUMem   ResourceType = "gpu_memory"  // GPU memory in bytes
	ResourceTypeStorage  ResourceType = "storage"     // Storage in bytes
	ResourceTypeJobs     ResourceType = "jobs"        // Concurrent job count
	ResourceTypeNodes    ResourceType = "nodes"       // Node count
	ResourceTypeCost     ResourceType = "cost"        // Cost in USD (for budget enforcement)
)

// QuotaScope defines at what level quotas are enforced
type QuotaScope string

const (
	QuotaScopeUser      QuotaScope = "user"
	QuotaScopeNamespace QuotaScope = "namespace"
	QuotaScopeTeam      QuotaScope = "team"
	QuotaScopeCluster   QuotaScope = "cluster"
	QuotaScopeGlobal    QuotaScope = "global"
)

// QuotaPeriod defines the time period for quota limits
type QuotaPeriod string

const (
	QuotaPeriodHourly  QuotaPeriod = "hourly"
	QuotaPeriodDaily   QuotaPeriod = "daily"
	QuotaPeriodWeekly  QuotaPeriod = "weekly"
	QuotaPeriodMonthly QuotaPeriod = "monthly"
	QuotaPeriodNone    QuotaPeriod = "none" // No time limit (absolute quota)
)

// QuotaDefinition defines a quota limit
type QuotaDefinition struct {
	// Unique identifier
	ID string `json:"id"`

	// Name for display
	Name string `json:"name"`

	// Description
	Description string `json:"description,omitempty"`

	// Scope and target
	Scope    QuotaScope `json:"scope"`
	TargetID string     `json:"target_id"` // user_id, namespace, team_id, etc.

	// Resource limits
	Limits []ResourceLimit `json:"limits"`

	// Priority (higher priority quotas are checked first)
	Priority int `json:"priority"`

	// Enabled
	Enabled bool `json:"enabled"`

	// Inheritance (parent quota ID for hierarchical quotas)
	ParentID string `json:"parent_id,omitempty"`

	// Created/Updated timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ResourceLimit defines a limit for a specific resource
type ResourceLimit struct {
	// Resource type
	Resource ResourceType `json:"resource"`

	// Hard limit (cannot be exceeded)
	HardLimit int64 `json:"hard_limit"`

	// Soft limit (warning threshold, may be exceeded with burst)
	SoftLimit int64 `json:"soft_limit,omitempty"`

	// Burst limit (maximum burst above soft limit)
	BurstLimit int64 `json:"burst_limit,omitempty"`

	// Period for time-based quotas
	Period QuotaPeriod `json:"period,omitempty"`

	// Unit for display (e.g., "cores", "GiB", "GPUs")
	Unit string `json:"unit,omitempty"`
}

// QuotaUsage tracks current usage against quotas
type QuotaUsage struct {
	// Quota reference
	QuotaID  string     `json:"quota_id"`
	Scope    QuotaScope `json:"scope"`
	TargetID string     `json:"target_id"`

	// Current usage by resource
	Usage map[ResourceType]*ResourceUsage `json:"usage"`

	// Last updated
	UpdatedAt time.Time `json:"updated_at"`
}

// ResourceUsage tracks usage for a specific resource
type ResourceUsage struct {
	// Current usage
	Current int64 `json:"current"`

	// Peak usage in current period
	Peak int64 `json:"peak"`

	// Historical usage (for trending)
	History []UsagePoint `json:"history,omitempty"`

	// Period start (for time-based quotas)
	PeriodStart time.Time `json:"period_start,omitempty"`
}

// UsagePoint represents a usage measurement at a point in time
type UsagePoint struct {
	Timestamp time.Time `json:"timestamp"`
	Value     int64     `json:"value"`
}

// QuotaCheckRequest represents a request to check quota availability
type QuotaCheckRequest struct {
	// Who is requesting
	UserID    string `json:"user_id"`
	Namespace string `json:"namespace"`
	Team      string `json:"team,omitempty"`
	Cluster   string `json:"cluster,omitempty"`

	// What resources are requested
	Resources map[ResourceType]int64 `json:"resources"`

	// Job metadata
	JobID   string `json:"job_id,omitempty"`
	JobName string `json:"job_name,omitempty"`

	// Optional: simulate only (don't reserve)
	DryRun bool `json:"dry_run,omitempty"`
}

// QuotaCheckResult represents the result of a quota check
type QuotaCheckResult struct {
	// Whether the request is allowed
	Allowed bool `json:"allowed"`

	// Reason if not allowed
	Reason string `json:"reason,omitempty"`

	// Which quota(s) were violated
	ViolatedQuotas []QuotaViolation `json:"violated_quotas,omitempty"`

	// Current usage summary
	UsageSummary map[ResourceType]*UsageSummary `json:"usage_summary,omitempty"`

	// Reservation ID if resources were reserved
	ReservationID string `json:"reservation_id,omitempty"`

	// Estimated wait time if queued
	EstimatedWait time.Duration `json:"estimated_wait,omitempty"`
}

// QuotaViolation describes a specific quota violation
type QuotaViolation struct {
	QuotaID   string       `json:"quota_id"`
	QuotaName string       `json:"quota_name"`
	Scope     QuotaScope   `json:"scope"`
	Resource  ResourceType `json:"resource"`
	Limit     int64        `json:"limit"`
	Current   int64        `json:"current"`
	Requested int64        `json:"requested"`
	Shortfall int64        `json:"shortfall"`
}

// UsageSummary provides a summary of usage for a resource
type UsageSummary struct {
	Resource   ResourceType `json:"resource"`
	Limit      int64        `json:"limit"`
	SoftLimit  int64        `json:"soft_limit,omitempty"`
	Current    int64        `json:"current"`
	Available  int64        `json:"available"`
	Percentage float64      `json:"percentage"`
	Status     UsageStatus  `json:"status"`
}

// UsageStatus indicates the status of resource usage
type UsageStatus string

const (
	UsageStatusNormal   UsageStatus = "normal"   // Below soft limit
	UsageStatusWarning  UsageStatus = "warning"  // Above soft limit, below hard limit
	UsageStatusCritical UsageStatus = "critical" // At or above hard limit
)

// Reservation represents a resource reservation
type Reservation struct {
	ID        string                  `json:"id"`
	QuotaID   string                  `json:"quota_id"`
	TargetID  string                  `json:"target_id"`
	JobID     string                  `json:"job_id"`
	Resources map[ResourceType]int64  `json:"resources"`
	CreatedAt time.Time               `json:"created_at"`
	ExpiresAt time.Time               `json:"expires_at"`
}

// ============================================================================
// QUOTA ENFORCER
// ============================================================================

// QuotaEnforcer enforces quotas at runtime
type QuotaEnforcer struct {
	mu           sync.RWMutex
	quotas       map[string]*QuotaDefinition // by ID
	quotasByScope map[QuotaScope]map[string][]*QuotaDefinition // by scope -> target_id -> quotas
	usage        map[string]*QuotaUsage      // by quota_id
	reservations map[string]*Reservation      // by reservation_id

	// Configuration
	reservationTTL    time.Duration
	cleanupInterval   time.Duration
	historyRetention  time.Duration
}

// EnforcerConfig configures the quota enforcer
type EnforcerConfig struct {
	ReservationTTL   time.Duration
	CleanupInterval  time.Duration
	HistoryRetention time.Duration
}

// DefaultEnforcerConfig returns sensible defaults
func DefaultEnforcerConfig() *EnforcerConfig {
	return &EnforcerConfig{
		ReservationTTL:   5 * time.Minute,
		CleanupInterval:  1 * time.Minute,
		HistoryRetention: 24 * time.Hour,
	}
}

// NewQuotaEnforcer creates a new quota enforcer
func NewQuotaEnforcer(config *EnforcerConfig) *QuotaEnforcer {
	if config == nil {
		config = DefaultEnforcerConfig()
	}

	e := &QuotaEnforcer{
		quotas:        make(map[string]*QuotaDefinition),
		quotasByScope: make(map[QuotaScope]map[string][]*QuotaDefinition),
		usage:         make(map[string]*QuotaUsage),
		reservations:  make(map[string]*Reservation),
		reservationTTL:   config.ReservationTTL,
		cleanupInterval:  config.CleanupInterval,
		historyRetention: config.HistoryRetention,
	}

	// Initialize scope maps
	for _, scope := range []QuotaScope{QuotaScopeUser, QuotaScopeNamespace, QuotaScopeTeam, QuotaScopeCluster, QuotaScopeGlobal} {
		e.quotasByScope[scope] = make(map[string][]*QuotaDefinition)
	}

	// Start cleanup goroutine
	go e.cleanupLoop()

	return e
}

// AddQuota adds a quota definition
func (e *QuotaEnforcer) AddQuota(quota *QuotaDefinition) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if quota.ID == "" {
		return fmt.Errorf("quota ID is required")
	}

	quota.CreatedAt = time.Now()
	quota.UpdatedAt = time.Now()

	e.quotas[quota.ID] = quota
	e.quotasByScope[quota.Scope][quota.TargetID] = append(e.quotasByScope[quota.Scope][quota.TargetID], quota)

	// Initialize usage tracking
	e.usage[quota.ID] = &QuotaUsage{
		QuotaID:   quota.ID,
		Scope:     quota.Scope,
		TargetID:  quota.TargetID,
		Usage:     make(map[ResourceType]*ResourceUsage),
		UpdatedAt: time.Now(),
	}

	return nil
}

// RemoveQuota removes a quota definition
func (e *QuotaEnforcer) RemoveQuota(quotaID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	quota, ok := e.quotas[quotaID]
	if !ok {
		return fmt.Errorf("quota not found: %s", quotaID)
	}

	delete(e.quotas, quotaID)
	delete(e.usage, quotaID)

	// Remove from scope index
	scoped := e.quotasByScope[quota.Scope][quota.TargetID]
	for i, q := range scoped {
		if q.ID == quotaID {
			e.quotasByScope[quota.Scope][quota.TargetID] = append(scoped[:i], scoped[i+1:]...)
			break
		}
	}

	return nil
}

// Check checks if a resource request can be satisfied within quotas
func (e *QuotaEnforcer) Check(ctx context.Context, req *QuotaCheckRequest) *QuotaCheckResult {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := &QuotaCheckResult{
		Allowed:      true,
		UsageSummary: make(map[ResourceType]*UsageSummary),
	}

	// Collect all applicable quotas
	applicableQuotas := e.getApplicableQuotas(req)

	// Check each quota
	for _, quota := range applicableQuotas {
		if !quota.Enabled {
			continue
		}

		usage := e.usage[quota.ID]
		if usage == nil {
			continue
		}

		for _, limit := range quota.Limits {
			requested := req.Resources[limit.Resource]
			if requested == 0 {
				continue
			}

			current := int64(0)
			if u := usage.Usage[limit.Resource]; u != nil {
				current = u.Current
			}

			// Check hard limit
			if current + requested > limit.HardLimit {
				result.Allowed = false
				result.ViolatedQuotas = append(result.ViolatedQuotas, QuotaViolation{
					QuotaID:   quota.ID,
					QuotaName: quota.Name,
					Scope:     quota.Scope,
					Resource:  limit.Resource,
					Limit:     limit.HardLimit,
					Current:   current,
					Requested: requested,
					Shortfall: (current + requested) - limit.HardLimit,
				})
			}

			// Build usage summary
			available := limit.HardLimit - current
			if available < 0 {
				available = 0
			}
			percentage := float64(current) / float64(limit.HardLimit) * 100

			status := UsageStatusNormal
			if limit.SoftLimit > 0 && current >= limit.SoftLimit {
				status = UsageStatusWarning
			}
			if current >= limit.HardLimit {
				status = UsageStatusCritical
			}

			result.UsageSummary[limit.Resource] = &UsageSummary{
				Resource:   limit.Resource,
				Limit:      limit.HardLimit,
				SoftLimit:  limit.SoftLimit,
				Current:    current,
				Available:  available,
				Percentage: percentage,
				Status:     status,
			}
		}
	}

	if !result.Allowed {
		result.Reason = buildViolationReason(result.ViolatedQuotas)
	}

	return result
}

// Reserve reserves resources for a job (call after Check returns Allowed=true)
func (e *QuotaEnforcer) Reserve(ctx context.Context, req *QuotaCheckRequest) (*QuotaCheckResult, error) {
	// First check if allowed
	result := e.Check(ctx, req)
	if !result.Allowed {
		return result, fmt.Errorf("quota exceeded: %s", result.Reason)
	}

	if req.DryRun {
		return result, nil
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	// Create reservation
	reservation := &Reservation{
		ID:        generateReservationID(),
		JobID:     req.JobID,
		Resources: req.Resources,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(e.reservationTTL),
	}

	// Update usage for all applicable quotas
	applicableQuotas := e.getApplicableQuotasLocked(req)
	for _, quota := range applicableQuotas {
		usage := e.usage[quota.ID]
		if usage == nil {
			continue
		}

		for resource, amount := range req.Resources {
			if usage.Usage[resource] == nil {
				usage.Usage[resource] = &ResourceUsage{
					PeriodStart: time.Now(),
				}
			}
			usage.Usage[resource].Current += amount
			if usage.Usage[resource].Current > usage.Usage[resource].Peak {
				usage.Usage[resource].Peak = usage.Usage[resource].Current
			}
			usage.UpdatedAt = time.Now()
		}

		reservation.QuotaID = quota.ID
		reservation.TargetID = quota.TargetID
	}

	e.reservations[reservation.ID] = reservation
	result.ReservationID = reservation.ID

	return result, nil
}

// Release releases a reservation (when job completes or is cancelled)
func (e *QuotaEnforcer) Release(ctx context.Context, reservationID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	reservation, ok := e.reservations[reservationID]
	if !ok {
		return fmt.Errorf("reservation not found: %s", reservationID)
	}

	// Decrease usage
	for _, quota := range e.quotas {
		if quota.TargetID != reservation.TargetID {
			continue
		}

		usage := e.usage[quota.ID]
		if usage == nil {
			continue
		}

		for resource, amount := range reservation.Resources {
			if usage.Usage[resource] != nil {
				usage.Usage[resource].Current -= amount
				if usage.Usage[resource].Current < 0 {
					usage.Usage[resource].Current = 0
				}
				usage.UpdatedAt = time.Now()
			}
		}
	}

	delete(e.reservations, reservationID)
	return nil
}

// GetUsage returns current usage for a quota
func (e *QuotaEnforcer) GetUsage(quotaID string) (*QuotaUsage, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	usage, ok := e.usage[quotaID]
	if !ok {
		return nil, fmt.Errorf("quota not found: %s", quotaID)
	}

	return usage, nil
}

// GetQuota returns a quota definition
func (e *QuotaEnforcer) GetQuota(quotaID string) (*QuotaDefinition, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	quota, ok := e.quotas[quotaID]
	if !ok {
		return nil, fmt.Errorf("quota not found: %s", quotaID)
	}

	return quota, nil
}

// ListQuotas returns all quotas for a scope and target
func (e *QuotaEnforcer) ListQuotas(scope QuotaScope, targetID string) []*QuotaDefinition {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.quotasByScope[scope][targetID]
}

// ============================================================================
// INTERNAL METHODS
// ============================================================================

func (e *QuotaEnforcer) getApplicableQuotas(req *QuotaCheckRequest) []*QuotaDefinition {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.getApplicableQuotasLocked(req)
}

func (e *QuotaEnforcer) getApplicableQuotasLocked(req *QuotaCheckRequest) []*QuotaDefinition {
	var quotas []*QuotaDefinition

	// User-level quotas
	quotas = append(quotas, e.quotasByScope[QuotaScopeUser][req.UserID]...)

	// Namespace-level quotas
	quotas = append(quotas, e.quotasByScope[QuotaScopeNamespace][req.Namespace]...)

	// Team-level quotas
	if req.Team != "" {
		quotas = append(quotas, e.quotasByScope[QuotaScopeTeam][req.Team]...)
	}

	// Cluster-level quotas
	if req.Cluster != "" {
		quotas = append(quotas, e.quotasByScope[QuotaScopeCluster][req.Cluster]...)
	}

	// Global quotas
	quotas = append(quotas, e.quotasByScope[QuotaScopeGlobal]["*"]...)

	return quotas
}

func (e *QuotaEnforcer) cleanupLoop() {
	ticker := time.NewTicker(e.cleanupInterval)
	defer ticker.Stop()

	for range ticker.C {
		e.cleanupExpiredReservations()
	}
}

func (e *QuotaEnforcer) cleanupExpiredReservations() {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := time.Now()
	for id, res := range e.reservations {
		if now.After(res.ExpiresAt) {
			// Release resources
			for _, quota := range e.quotas {
				if quota.TargetID != res.TargetID {
					continue
				}

				usage := e.usage[quota.ID]
				if usage == nil {
					continue
				}

				for resource, amount := range res.Resources {
					if usage.Usage[resource] != nil {
						usage.Usage[resource].Current -= amount
						if usage.Usage[resource].Current < 0 {
							usage.Usage[resource].Current = 0
						}
					}
				}
			}

			delete(e.reservations, id)
		}
	}
}

func buildViolationReason(violations []QuotaViolation) string {
	if len(violations) == 0 {
		return ""
	}

	if len(violations) == 1 {
		v := violations[0]
		return fmt.Sprintf("%s quota exceeded for %s: requested %d, available %d (limit %d)",
			v.Scope, v.Resource, v.Requested, v.Limit-v.Current, v.Limit)
	}

	return fmt.Sprintf("%d quota limits exceeded", len(violations))
}

func generateReservationID() string {
	return fmt.Sprintf("res-%d", time.Now().UnixNano())
}

// ============================================================================
// PREDEFINED QUOTA TEMPLATES
// ============================================================================

// StandardUserQuota creates a standard user quota
func StandardUserQuota(userID string) *QuotaDefinition {
	return &QuotaDefinition{
		ID:       fmt.Sprintf("user-%s-standard", userID),
		Name:     fmt.Sprintf("Standard quota for %s", userID),
		Scope:    QuotaScopeUser,
		TargetID: userID,
		Enabled:  true,
		Priority: 100,
		Limits: []ResourceLimit{
			{Resource: ResourceTypeCPU, HardLimit: 64, SoftLimit: 48, Unit: "cores"},
			{Resource: ResourceTypeMemory, HardLimit: 256 * 1024 * 1024 * 1024, SoftLimit: 192 * 1024 * 1024 * 1024, Unit: "bytes"},
			{Resource: ResourceTypeGPU, HardLimit: 8, SoftLimit: 6, Unit: "GPUs"},
			{Resource: ResourceTypeJobs, HardLimit: 10, SoftLimit: 8, Unit: "jobs"},
		},
	}
}

// EnterpriseUserQuota creates an enterprise user quota
func EnterpriseUserQuota(userID string) *QuotaDefinition {
	return &QuotaDefinition{
		ID:       fmt.Sprintf("user-%s-enterprise", userID),
		Name:     fmt.Sprintf("Enterprise quota for %s", userID),
		Scope:    QuotaScopeUser,
		TargetID: userID,
		Enabled:  true,
		Priority: 100,
		Limits: []ResourceLimit{
			{Resource: ResourceTypeCPU, HardLimit: 512, SoftLimit: 400, Unit: "cores"},
			{Resource: ResourceTypeMemory, HardLimit: 2 * 1024 * 1024 * 1024 * 1024, SoftLimit: 1.5 * 1024 * 1024 * 1024 * 1024, Unit: "bytes"},
			{Resource: ResourceTypeGPU, HardLimit: 64, SoftLimit: 48, Unit: "GPUs"},
			{Resource: ResourceTypeJobs, HardLimit: 100, SoftLimit: 80, Unit: "jobs"},
		},
	}
}

// NamespaceQuota creates a namespace quota
func NamespaceQuota(namespace string, cpuCores, memoryGiB, gpus, jobs int64) *QuotaDefinition {
	return &QuotaDefinition{
		ID:       fmt.Sprintf("ns-%s", namespace),
		Name:     fmt.Sprintf("Namespace quota for %s", namespace),
		Scope:    QuotaScopeNamespace,
		TargetID: namespace,
		Enabled:  true,
		Priority: 50,
		Limits: []ResourceLimit{
			{Resource: ResourceTypeCPU, HardLimit: cpuCores, SoftLimit: cpuCores * 80 / 100, Unit: "cores"},
			{Resource: ResourceTypeMemory, HardLimit: memoryGiB * 1024 * 1024 * 1024, SoftLimit: memoryGiB * 80 * 1024 * 1024 * 1024 / 100, Unit: "bytes"},
			{Resource: ResourceTypeGPU, HardLimit: gpus, SoftLimit: gpus * 80 / 100, Unit: "GPUs"},
			{Resource: ResourceTypeJobs, HardLimit: jobs, SoftLimit: jobs * 80 / 100, Unit: "jobs"},
		},
	}
}

// ClusterQuota creates a cluster-wide quota
func ClusterQuota(clusterID string, cpuCores, memoryGiB, gpus, jobs int64) *QuotaDefinition {
	return &QuotaDefinition{
		ID:       fmt.Sprintf("cluster-%s", clusterID),
		Name:     fmt.Sprintf("Cluster quota for %s", clusterID),
		Scope:    QuotaScopeCluster,
		TargetID: clusterID,
		Enabled:  true,
		Priority: 10,
		Limits: []ResourceLimit{
			{Resource: ResourceTypeCPU, HardLimit: cpuCores, SoftLimit: cpuCores * 90 / 100, Unit: "cores"},
			{Resource: ResourceTypeMemory, HardLimit: memoryGiB * 1024 * 1024 * 1024, SoftLimit: memoryGiB * 90 * 1024 * 1024 * 1024 / 100, Unit: "bytes"},
			{Resource: ResourceTypeGPU, HardLimit: gpus, SoftLimit: gpus * 90 / 100, Unit: "GPUs"},
			{Resource: ResourceTypeJobs, HardLimit: jobs, SoftLimit: jobs * 90 / 100, Unit: "jobs"},
		},
	}
}

// ============================================================================
// GLOBAL ENFORCER
// ============================================================================

var (
	globalEnforcer *QuotaEnforcer
	globalEnforcerMu sync.RWMutex
)

func init() {
	globalEnforcer = NewQuotaEnforcer(nil)
}

// SetGlobalEnforcer sets the global quota enforcer
func SetGlobalEnforcer(e *QuotaEnforcer) {
	globalEnforcerMu.Lock()
	defer globalEnforcerMu.Unlock()
	globalEnforcer = e
}

// GetGlobalEnforcer returns the global quota enforcer
func GetGlobalEnforcer() *QuotaEnforcer {
	globalEnforcerMu.RLock()
	defer globalEnforcerMu.RUnlock()
	return globalEnforcer
}

// Check performs a quota check using the global enforcer
func Check(ctx context.Context, req *QuotaCheckRequest) *QuotaCheckResult {
	return GetGlobalEnforcer().Check(ctx, req)
}

// Reserve reserves resources using the global enforcer
func Reserve(ctx context.Context, req *QuotaCheckRequest) (*QuotaCheckResult, error) {
	return GetGlobalEnforcer().Reserve(ctx, req)
}

// Release releases a reservation using the global enforcer
func Release(ctx context.Context, reservationID string) error {
	return GetGlobalEnforcer().Release(ctx, reservationID)
}
