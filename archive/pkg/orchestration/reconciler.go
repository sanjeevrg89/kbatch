//go:build ignore

// Package orchestration provides state reconciliation and conflict resolution
package orchestration

import (
	"context"
	"fmt"
	"time"

	"github.com/sirupsen/logrus"
)

var reconcileLog = logrus.WithField("component", "reconciler")

// ConflictResolutionStrategy defines how to resolve state conflicts
type ConflictResolutionStrategy string

const (
	// StrategySourceOfTruth - use external orchestrator as source of truth
	StrategySourceOfTruth ConflictResolutionStrategy = "source_of_truth"
	// StrategyDatabase - use database as source of truth
	StrategyDatabase ConflictResolutionStrategy = "database"
	// StrategyMostRecent - use most recently updated state
	StrategyMostRecent ConflictResolutionStrategy = "most_recent"
	// StrategyHighestVersion - use state with highest version (optimistic locking)
	StrategyHighestVersion ConflictResolutionStrategy = "highest_version"
	// StrategyManual - require manual resolution
	StrategyManual ConflictResolutionStrategy = "manual"
)

// Conflict represents a state conflict
type Conflict struct {
	JobID          string     `json:"job_id"`
	DBState        *JobState  `json:"db_state"`
	ExternalState  *JobState  `json:"external_state"`
	ConflictType   string     `json:"conflict_type"`
	DetectedAt     time.Time  `json:"detected_at"`
	Resolved       bool       `json:"resolved"`
	Resolution     string     `json:"resolution,omitempty"`
	ResolvedAt     *time.Time `json:"resolved_at,omitempty"`
}

// ConflictResolver handles state conflict detection and resolution
type ConflictResolver struct {
	strategy ConflictResolutionStrategy
	manual   map[string]*Conflict // Track manual resolution conflicts
}

// NewConflictResolver creates a new conflict resolver
func NewConflictResolver() *ConflictResolver {
	return &ConflictResolver{
		strategy: StrategyMostRecent,
		manual:   make(map[string]*Conflict),
	}
}

// SetStrategy sets the conflict resolution strategy
func (r *ConflictResolver) SetStrategy(strategy ConflictResolutionStrategy) {
	r.strategy = strategy
	reconcileLog.Infof("Conflict resolution strategy set to: %s", strategy)
}

// DetectConflict detects if there's a conflict between two states
func (r *ConflictResolver) DetectConflict(ctx context.Context, dbState, externalState *JobState) *Conflict {
	if dbState == nil || externalState == nil {
		return nil
	}

	conflict := &Conflict{
		JobID:         dbState.JobID,
		DBState:       dbState,
		ExternalState: externalState,
		DetectedAt:    time.Now(),
	}

	// Check for status mismatch
	if dbState.Status != externalState.Status {
		conflict.ConflictType = "status_mismatch"
		return conflict
	}

	// Check for priority mismatch
	if dbState.Priority != externalState.Priority {
		conflict.ConflictType = "priority_mismatch"
		return conflict
	}

	// Check for node assignment mismatch
	if len(dbState.Nodes) > 0 && len(externalState.Nodes) > 0 {
		if !stringSlicesEqual(dbState.Nodes, externalState.Nodes) {
			conflict.ConflictType = "node_mismatch"
			return conflict
		}
	}

	// Check for resource mismatch
	if dbState.Resources.GPUs != externalState.Resources.GPUs ||
		dbState.Resources.CPU != externalState.Resources.CPU ||
		dbState.Resources.MemoryMB != externalState.Resources.MemoryMB {
		conflict.ConflictType = "resource_mismatch"
		return conflict
	}

	// No conflict
	return nil
}

// ResolveConflict resolves a conflict using the configured strategy
func (r *ConflictResolver) ResolveConflict(ctx context.Context, dbState, externalState *JobState) (*JobState, error) {
	conflict := r.DetectConflict(ctx, dbState, externalState)
	if conflict == nil {
		// No conflict, return either state
		return dbState, nil
	}

	reconcileLog.Warnf("Resolving conflict for job %s: %s (strategy: %s)",
		conflict.JobID, conflict.ConflictType, r.strategy)

	var resolved *JobState
	var err error

	switch r.strategy {
	case StrategySourceOfTruth:
		resolved = externalState
		conflict.Resolution = "used_external_state"

	case StrategyDatabase:
		resolved = dbState
		conflict.Resolution = "used_database_state"

	case StrategyMostRecent:
		if externalState.LastSyncTime.After(dbState.LastSyncTime) {
			resolved = externalState
			conflict.Resolution = "used_most_recent_external"
		} else {
			resolved = dbState
			conflict.Resolution = "used_most_recent_database"
		}

	case StrategyHighestVersion:
		if externalState.Version > dbState.Version {
			resolved = externalState
			conflict.Resolution = "used_highest_version_external"
		} else {
			resolved = dbState
			conflict.Resolution = "used_highest_version_database"
		}

	case StrategyManual:
		// Store for manual resolution
		r.manual[conflict.JobID] = conflict
		err = fmt.Errorf("conflict requires manual resolution: %s", conflict.ConflictType)
		return nil, err

	default:
		// Default to most recent
		if externalState.LastSyncTime.After(dbState.LastSyncTime) {
			resolved = externalState
		} else {
			resolved = dbState
		}
		conflict.Resolution = "default_most_recent"
	}

	conflict.Resolved = true
	now := time.Now()
	conflict.ResolvedAt = &now

	reconcileLog.Infof("Conflict resolved for job %s: %s", conflict.JobID, conflict.Resolution)

	// Increment version on resolved state
	resolved.Version++
	resolved.ConflictDetected = false

	return resolved, nil
}

// GetPendingManualConflicts returns conflicts pending manual resolution
func (r *ConflictResolver) GetPendingManualConflicts() []*Conflict {
	conflicts := make([]*Conflict, 0, len(r.manual))
	for _, c := range r.manual {
		if !c.Resolved {
			conflicts = append(conflicts, c)
		}
	}
	return conflicts
}

// ResolveManually manually resolves a conflict
func (r *ConflictResolver) ResolveManually(jobID string, chosenState *JobState) error {
	conflict, ok := r.manual[jobID]
	if !ok {
		return fmt.Errorf("no pending conflict for job %s", jobID)
	}

	// Validate that the chosen state matches one of the conflicting states
	if chosenState.JobID != conflict.DBState.JobID {
		return fmt.Errorf("chosen state doesn't match conflict job ID")
	}

	conflict.Resolved = true
	now := time.Now()
	conflict.ResolvedAt = &now
	conflict.Resolution = "manual_resolution"

	delete(r.manual, jobID)
	reconcileLog.Infof("Manually resolved conflict for job %s", jobID)

	return nil
}

// stringSlicesEqual compares two string slices
func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// StateReconciler handles state reconciliation across orchestrators
type StateReconciler struct {
	reconciliationInterval time.Duration
	maxReconciliationAge  time.Duration
}

// NewStateReconciler creates a new state reconciler
func NewStateReconciler() *StateReconciler {
	return &StateReconciler{
		reconciliationInterval: 5 * time.Minute,
		maxReconciliationAge:   1 * time.Hour,
	}
}

// ReconcileAll performs a full reconciliation across all orchestrators
// Note: This is a placeholder implementation - full reconciliation would require
// additional database methods that can be added incrementally
func (r *StateReconciler) ReconcileAll(ctx context.Context, db interface{}, orchestrators map[OrchestratorType]OrchestratorClient) error {
	reconcileLog.Info("Starting full state reconciliation (placeholder)")

	// For now, just verify all orchestrators are accessible
	for orchType, client := range orchestrators {
		if err := client.GetStatus(ctx); err != nil {
			reconcileLog.Warnf("Orchestrator %s not accessible: %v", orchType, err)
		} else {
			reconcileLog.Debugf("Orchestrator %s is accessible", orchType)
		}
	}

	return nil
}

// ReconcileJob reconciles a single job's state
func (r *StateReconciler) ReconcileJob(ctx context.Context, job interface{}, db interface{}, orchestrators map[OrchestratorType]OrchestratorClient) error {
	// Placeholder implementation
	// Full implementation would need additional database methods
	reconcileLog.Debugf("ReconcileJob called (placeholder)")
	return nil
}

// ReconcileJobState reconciles specific job state fields
func (r *StateReconciler) ReconcileJobState(ctx context.Context, jobID string, db interface{}, orchestrators map[OrchestratorType]OrchestratorClient) error {
	// Placeholder implementation
	reconcileLog.Debugf("ReconcileJobState called for job %s (placeholder)", jobID)
	return nil
}

// statesMatch checks if two job states are equivalent
func (r *StateReconciler) statesMatch(dbState, externalState *JobState) bool {
	if dbState.Status != externalState.Status {
		return false
	}

	// For terminal states, also check exit codes
	if dbState.Status == "completed" || dbState.Status == "failed" {
		if (dbState.ExitCode == nil) != (externalState.ExitCode == nil) {
			return false
		}
		if dbState.ExitCode != nil && externalState.ExitCode != nil {
			if *dbState.ExitCode != *externalState.ExitCode {
				return false
			}
		}
	}

	return true
}

// SetReconciliationInterval sets the reconciliation interval
func (r *StateReconciler) SetReconciliationInterval(interval time.Duration) {
	r.reconciliationInterval = interval
}

// SetMaxReconciliationAge sets the maximum age for reconciliation
func (r *StateReconciler) SetMaxReconciliationAge(age time.Duration) {
	r.maxReconciliationAge = age
}
