// Package consensus implements the replicated state machine for Quantum
package consensus

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// ============================================================================
// QUANTUM STATE MACHINE
// ============================================================================

// QuantumState represents the replicated state of the Quantum control plane
type QuantumState struct {
	// Jobs
	Jobs map[string]*JobState `json:"jobs"`

	// Clusters
	Clusters map[string]*ClusterState `json:"clusters"`

	// Quotas
	Quotas map[string]*QuotaState `json:"quotas"`

	// Configuration
	Config map[string]string `json:"config"`

	// Metadata
	Version     uint64    `json:"version"`
	LastUpdated time.Time `json:"last_updated"`
}

// JobState represents a job in the replicated state
type JobState struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Status       string            `json:"status"`
	ClusterID    string            `json:"cluster_id"`
	Namespace    string            `json:"namespace"`
	UserID       string            `json:"user_id"`
	Priority     int               `json:"priority"`
	Resources    *ResourceState    `json:"resources"`
	CreatedAt    time.Time         `json:"created_at"`
	StartedAt    *time.Time        `json:"started_at,omitempty"`
	CompletedAt  *time.Time        `json:"completed_at,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// ResourceState represents resource requests
type ResourceState struct {
	CPUs    int64  `json:"cpus"`
	Memory  int64  `json:"memory"` // bytes
	GPUs    int    `json:"gpus"`
	GPUType string `json:"gpu_type,omitempty"`
}

// ClusterState represents a cluster in the replicated state
type ClusterState struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Cloud         string            `json:"cloud"`
	Region        string            `json:"region"`
	Status        string            `json:"status"`
	Capacity      *CapacityState    `json:"capacity"`
	Available     *CapacityState    `json:"available"`
	LastHeartbeat time.Time         `json:"last_heartbeat"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

// CapacityState represents cluster capacity
type CapacityState struct {
	CPUs   int64 `json:"cpus"`
	Memory int64 `json:"memory"`
	GPUs   int   `json:"gpus"`
}

// QuotaState represents quota configuration
type QuotaState struct {
	Scope     string         `json:"scope"` // user, namespace, cluster
	ScopeID   string         `json:"scope_id"`
	Limits    *ResourceState `json:"limits"`
	Used      *ResourceState `json:"used"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// ============================================================================
// STATE MACHINE IMPLEMENTATION
// ============================================================================

// QuantumStateMachine implements StateMachine for Quantum
type QuantumStateMachine struct {
	mu    sync.RWMutex
	state *QuantumState

	// Callbacks for state changes
	onJobCreate    func(job *JobState)
	onJobUpdate    func(job *JobState)
	onJobDelete    func(jobID string)
	onClusterAdd   func(cluster *ClusterState)
	onClusterRemove func(clusterID string)
}

// NewQuantumStateMachine creates a new Quantum state machine
func NewQuantumStateMachine() *QuantumStateMachine {
	return &QuantumStateMachine{
		state: &QuantumState{
			Jobs:     make(map[string]*JobState),
			Clusters: make(map[string]*ClusterState),
			Quotas:   make(map[string]*QuotaState),
			Config:   make(map[string]string),
			Version:  0,
		},
	}
}

// Apply applies a command to the state machine
func (sm *QuantumStateMachine) Apply(cmd []byte) (interface{}, error) {
	var command Command
	if err := json.Unmarshal(cmd, &command); err != nil {
		return nil, fmt.Errorf("failed to unmarshal command: %w", err)
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.state.Version++
	sm.state.LastUpdated = time.Now()

	switch command.Type {
	case CommandTypeJobCreate:
		return sm.applyJobCreate(command)
	case CommandTypeJobUpdate:
		return sm.applyJobUpdate(command)
	case CommandTypeJobDelete:
		return sm.applyJobDelete(command)
	case CommandTypeClusterAdd:
		return sm.applyClusterAdd(command)
	case CommandTypeClusterRemove:
		return sm.applyClusterRemove(command)
	case CommandTypeQuotaUpdate:
		return sm.applyQuotaUpdate(command)
	case CommandTypeConfigUpdate:
		return sm.applyConfigUpdate(command)
	default:
		return nil, fmt.Errorf("unknown command type: %s", command.Type)
	}
}

func (sm *QuantumStateMachine) applyJobCreate(cmd Command) (interface{}, error) {
	var job JobState
	if err := json.Unmarshal(cmd.Value, &job); err != nil {
		return nil, err
	}

	job.CreatedAt = cmd.Timestamp
	sm.state.Jobs[job.ID] = &job

	if sm.onJobCreate != nil {
		go sm.onJobCreate(&job)
	}

	return &job, nil
}

func (sm *QuantumStateMachine) applyJobUpdate(cmd Command) (interface{}, error) {
	var update JobState
	if err := json.Unmarshal(cmd.Value, &update); err != nil {
		return nil, err
	}

	existing, ok := sm.state.Jobs[update.ID]
	if !ok {
		return nil, fmt.Errorf("job not found: %s", update.ID)
	}

	// Update fields
	if update.Status != "" {
		existing.Status = update.Status
	}
	if update.ClusterID != "" {
		existing.ClusterID = update.ClusterID
	}
	if update.StartedAt != nil {
		existing.StartedAt = update.StartedAt
	}
	if update.CompletedAt != nil {
		existing.CompletedAt = update.CompletedAt
	}

	if sm.onJobUpdate != nil {
		go sm.onJobUpdate(existing)
	}

	return existing, nil
}

func (sm *QuantumStateMachine) applyJobDelete(cmd Command) (interface{}, error) {
	jobID := cmd.Key
	delete(sm.state.Jobs, jobID)

	if sm.onJobDelete != nil {
		go sm.onJobDelete(jobID)
	}

	return nil, nil
}

func (sm *QuantumStateMachine) applyClusterAdd(cmd Command) (interface{}, error) {
	var cluster ClusterState
	if err := json.Unmarshal(cmd.Value, &cluster); err != nil {
		return nil, err
	}

	sm.state.Clusters[cluster.ID] = &cluster

	if sm.onClusterAdd != nil {
		go sm.onClusterAdd(&cluster)
	}

	return &cluster, nil
}

func (sm *QuantumStateMachine) applyClusterRemove(cmd Command) (interface{}, error) {
	clusterID := cmd.Key
	delete(sm.state.Clusters, clusterID)

	if sm.onClusterRemove != nil {
		go sm.onClusterRemove(clusterID)
	}

	return nil, nil
}

func (sm *QuantumStateMachine) applyQuotaUpdate(cmd Command) (interface{}, error) {
	var quota QuotaState
	if err := json.Unmarshal(cmd.Value, &quota); err != nil {
		return nil, err
	}

	key := fmt.Sprintf("%s/%s", quota.Scope, quota.ScopeID)
	quota.UpdatedAt = cmd.Timestamp
	sm.state.Quotas[key] = &quota

	return &quota, nil
}

func (sm *QuantumStateMachine) applyConfigUpdate(cmd Command) (interface{}, error) {
	sm.state.Config[cmd.Key] = string(cmd.Value)
	return nil, nil
}

// Snapshot returns a snapshot of the current state
func (sm *QuantumStateMachine) Snapshot() ([]byte, error) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	return json.Marshal(sm.state)
}

// Restore restores state from a snapshot
func (sm *QuantumStateMachine) Restore(snapshot []byte) error {
	var state QuantumState
	if err := json.Unmarshal(snapshot, &state); err != nil {
		return err
	}

	sm.mu.Lock()
	sm.state = &state
	sm.mu.Unlock()

	return nil
}

// ============================================================================
// STATE QUERIES
// ============================================================================

// GetJob returns a job by ID
func (sm *QuantumStateMachine) GetJob(id string) (*JobState, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	job, ok := sm.state.Jobs[id]
	return job, ok
}

// GetJobs returns all jobs
func (sm *QuantumStateMachine) GetJobs() []*JobState {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	jobs := make([]*JobState, 0, len(sm.state.Jobs))
	for _, job := range sm.state.Jobs {
		jobs = append(jobs, job)
	}
	return jobs
}

// GetJobsByUser returns jobs for a user
func (sm *QuantumStateMachine) GetJobsByUser(userID string) []*JobState {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	jobs := make([]*JobState, 0)
	for _, job := range sm.state.Jobs {
		if job.UserID == userID {
			jobs = append(jobs, job)
		}
	}
	return jobs
}

// GetJobsByCluster returns jobs running on a cluster
func (sm *QuantumStateMachine) GetJobsByCluster(clusterID string) []*JobState {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	jobs := make([]*JobState, 0)
	for _, job := range sm.state.Jobs {
		if job.ClusterID == clusterID {
			jobs = append(jobs, job)
		}
	}
	return jobs
}

// GetCluster returns a cluster by ID
func (sm *QuantumStateMachine) GetCluster(id string) (*ClusterState, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	cluster, ok := sm.state.Clusters[id]
	return cluster, ok
}

// GetClusters returns all clusters
func (sm *QuantumStateMachine) GetClusters() []*ClusterState {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	clusters := make([]*ClusterState, 0, len(sm.state.Clusters))
	for _, cluster := range sm.state.Clusters {
		clusters = append(clusters, cluster)
	}
	return clusters
}

// GetHealthyClusters returns clusters that are healthy
func (sm *QuantumStateMachine) GetHealthyClusters() []*ClusterState {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	clusters := make([]*ClusterState, 0)
	for _, cluster := range sm.state.Clusters {
		if cluster.Status == "healthy" || cluster.Status == "active" {
			clusters = append(clusters, cluster)
		}
	}
	return clusters
}

// GetQuota returns a quota by scope
func (sm *QuantumStateMachine) GetQuota(scope, scopeID string) (*QuotaState, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	key := fmt.Sprintf("%s/%s", scope, scopeID)
	quota, ok := sm.state.Quotas[key]
	return quota, ok
}

// GetConfig returns a config value
func (sm *QuantumStateMachine) GetConfig(key string) (string, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	value, ok := sm.state.Config[key]
	return value, ok
}

// GetVersion returns the current state version
func (sm *QuantumStateMachine) GetVersion() uint64 {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.state.Version
}

// ============================================================================
// CALLBACKS
// ============================================================================

// OnJobCreate sets the callback for job creation
func (sm *QuantumStateMachine) OnJobCreate(fn func(*JobState)) {
	sm.onJobCreate = fn
}

// OnJobUpdate sets the callback for job updates
func (sm *QuantumStateMachine) OnJobUpdate(fn func(*JobState)) {
	sm.onJobUpdate = fn
}

// OnJobDelete sets the callback for job deletion
func (sm *QuantumStateMachine) OnJobDelete(fn func(string)) {
	sm.onJobDelete = fn
}

// OnClusterAdd sets the callback for cluster addition
func (sm *QuantumStateMachine) OnClusterAdd(fn func(*ClusterState)) {
	sm.onClusterAdd = fn
}

// OnClusterRemove sets the callback for cluster removal
func (sm *QuantumStateMachine) OnClusterRemove(fn func(string)) {
	sm.onClusterRemove = fn
}

// ============================================================================
// COMMAND BUILDERS
// ============================================================================

// BuildJobCreateCommand builds a job create command
func BuildJobCreateCommand(job *JobState, requestID string) ([]byte, error) {
	value, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}

	cmd := Command{
		Type:      CommandTypeJobCreate,
		Key:       job.ID,
		Value:     value,
		Timestamp: time.Now(),
		RequestID: requestID,
	}

	return json.Marshal(cmd)
}

// BuildJobUpdateCommand builds a job update command
func BuildJobUpdateCommand(job *JobState, requestID string) ([]byte, error) {
	value, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}

	cmd := Command{
		Type:      CommandTypeJobUpdate,
		Key:       job.ID,
		Value:     value,
		Timestamp: time.Now(),
		RequestID: requestID,
	}

	return json.Marshal(cmd)
}

// BuildJobDeleteCommand builds a job delete command
func BuildJobDeleteCommand(jobID, requestID string) ([]byte, error) {
	cmd := Command{
		Type:      CommandTypeJobDelete,
		Key:       jobID,
		Timestamp: time.Now(),
		RequestID: requestID,
	}

	return json.Marshal(cmd)
}

// BuildClusterAddCommand builds a cluster add command
func BuildClusterAddCommand(cluster *ClusterState, requestID string) ([]byte, error) {
	value, err := json.Marshal(cluster)
	if err != nil {
		return nil, err
	}

	cmd := Command{
		Type:      CommandTypeClusterAdd,
		Key:       cluster.ID,
		Value:     value,
		Timestamp: time.Now(),
		RequestID: requestID,
	}

	return json.Marshal(cmd)
}

// BuildClusterRemoveCommand builds a cluster remove command
func BuildClusterRemoveCommand(clusterID, requestID string) ([]byte, error) {
	cmd := Command{
		Type:      CommandTypeClusterRemove,
		Key:       clusterID,
		Timestamp: time.Now(),
		RequestID: requestID,
	}

	return json.Marshal(cmd)
}

// BuildQuotaUpdateCommand builds a quota update command
func BuildQuotaUpdateCommand(quota *QuotaState, requestID string) ([]byte, error) {
	value, err := json.Marshal(quota)
	if err != nil {
		return nil, err
	}

	key := fmt.Sprintf("%s/%s", quota.Scope, quota.ScopeID)
	cmd := Command{
		Type:      CommandTypeQuotaUpdate,
		Key:       key,
		Value:     value,
		Timestamp: time.Now(),
		RequestID: requestID,
	}

	return json.Marshal(cmd)
}
