// Package consensus implements High Availability (HA) for Quantum control plane
// Provides automatic failover, health monitoring, and cluster coordination
package consensus

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// ============================================================================
// HA MANAGER
// ============================================================================

// HAConfig configures the HA manager
type HAConfig struct {
	// Node identity
	NodeID      NodeID
	NodeAddress string
	RPCPort     int

	// etcd endpoints
	EtcdEndpoints []string

	// Timing
	HealthCheckInterval time.Duration // How often to check health (default: 5s)
	FailoverTimeout     time.Duration // Max time for failover (default: 30s)
	LeaderLeaseTimeout  time.Duration // Leader lease TTL (default: 10s)

	// Callbacks
	OnBecomeLeader   func()
	OnBecomeFollower func()
	OnLeaderChange   func(newLeader NodeID)
	OnHealthChange   func(healthy bool)
}

// DefaultHAConfig returns production-ready defaults
func DefaultHAConfig() *HAConfig {
	return &HAConfig{
		HealthCheckInterval: 5 * time.Second,
		FailoverTimeout:     30 * time.Second,
		LeaderLeaseTimeout:  10 * time.Second,
	}
}

// HAManager manages high availability for the Quantum control plane
type HAManager struct {
	config *HAConfig

	// Consensus
	consensus *EtcdConsensus
	stateMachine *QuantumStateMachine

	// State
	isReady    atomic.Bool
	isHealthy  atomic.Bool
	startTime  time.Time

	// Lifecycle
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	shutdownCh chan struct{}

	mu sync.RWMutex
}

// NewHAManager creates a new HA manager
func NewHAManager(config *HAConfig) (*HAManager, error) {
	if config == nil {
		config = DefaultHAConfig()
	}

	if config.NodeID == "" {
		return nil, fmt.Errorf("node ID required")
	}

	if len(config.EtcdEndpoints) == 0 {
		return nil, fmt.Errorf("etcd endpoints required")
	}

	return &HAManager{
		config:     config,
		shutdownCh: make(chan struct{}),
	}, nil
}

// Start starts the HA manager
func (h *HAManager) Start(ctx context.Context) error {
	h.ctx, h.cancel = context.WithCancel(ctx)
	h.startTime = time.Now()

	// Create state machine
	h.stateMachine = NewQuantumStateMachine()

	// Create consensus configuration
	consensusConfig := &ClusterConfig{
		NodeID:             h.config.NodeID,
		NodeAddress:        h.config.NodeAddress,
		RPCPort:            h.config.RPCPort,
		EtcdEndpoints:      h.config.EtcdEndpoints,
		EtcdDialTimeout:    5 * time.Second,
		EtcdPrefix:         "/quantum",
		HeartbeatInterval:  150 * time.Millisecond,
		ElectionTimeout:    time.Second,
		LeaderLeaseTimeout: h.config.LeaderLeaseTimeout,
		OnBecomeLeader:     h.onBecomeLeader,
		OnBecomeFollower:   h.onBecomeFollower,
		OnLeaderChange:     h.onLeaderChange,
	}

	// Create consensus
	consensus, err := NewEtcdConsensus(consensusConfig, h.stateMachine)
	if err != nil {
		return fmt.Errorf("failed to create consensus: %w", err)
	}
	h.consensus = consensus

	// Start consensus
	if err := consensus.Start(ctx); err != nil {
		return fmt.Errorf("failed to start consensus: %w", err)
	}

	// Start health monitoring
	h.wg.Add(1)
	go h.healthMonitorLoop()

	// Wait for initial leader election
	leaderCtx, cancel := context.WithTimeout(ctx, h.config.FailoverTimeout)
	defer cancel()

	leader, err := consensus.WaitForLeader(leaderCtx)
	if err != nil {
		consensus.Stop(ctx)
		return fmt.Errorf("failed to elect leader: %w", err)
	}

	h.isReady.Store(true)
	h.isHealthy.Store(true)

	fmt.Printf("HA Manager started. Leader: %s, This node: %s\n", leader, h.config.NodeID)

	return nil
}

// Stop stops the HA manager
func (h *HAManager) Stop(ctx context.Context) error {
	close(h.shutdownCh)
	h.cancel()

	// Stop consensus
	if h.consensus != nil {
		if err := h.consensus.Stop(ctx); err != nil {
			return fmt.Errorf("failed to stop consensus: %w", err)
		}
	}

	// Wait for goroutines
	done := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
	}

	return nil
}

// ============================================================================
// LEADERSHIP
// ============================================================================

// IsLeader returns true if this node is the leader
func (h *HAManager) IsLeader() bool {
	if h.consensus == nil {
		return false
	}
	return h.consensus.IsLeader()
}

// GetLeader returns the current leader
func (h *HAManager) GetLeader() (NodeID, error) {
	if h.consensus == nil {
		return "", ErrShutdown
	}
	return h.consensus.GetLeader()
}

// WaitForLeader waits for a leader to be elected
func (h *HAManager) WaitForLeader(ctx context.Context) (NodeID, error) {
	if h.consensus == nil {
		return "", ErrShutdown
	}
	return h.consensus.WaitForLeader(ctx)
}

func (h *HAManager) onBecomeLeader() {
	fmt.Printf("Node %s became leader\n", h.config.NodeID)
	if h.config.OnBecomeLeader != nil {
		h.config.OnBecomeLeader()
	}
}

func (h *HAManager) onBecomeFollower() {
	fmt.Printf("Node %s became follower\n", h.config.NodeID)
	if h.config.OnBecomeFollower != nil {
		h.config.OnBecomeFollower()
	}
}

func (h *HAManager) onLeaderChange(newLeader NodeID) {
	fmt.Printf("Leader changed to %s\n", newLeader)
	if h.config.OnLeaderChange != nil {
		h.config.OnLeaderChange(newLeader)
	}
}

// ============================================================================
// STATE MACHINE OPERATIONS
// ============================================================================

// CreateJob creates a job through consensus
func (h *HAManager) CreateJob(ctx context.Context, job *JobState, requestID string) error {
	cmd, err := BuildJobCreateCommand(job, requestID)
	if err != nil {
		return err
	}

	_, err = h.consensus.Apply(ctx, cmd)
	return err
}

// UpdateJob updates a job through consensus
func (h *HAManager) UpdateJob(ctx context.Context, job *JobState, requestID string) error {
	cmd, err := BuildJobUpdateCommand(job, requestID)
	if err != nil {
		return err
	}

	_, err = h.consensus.Apply(ctx, cmd)
	return err
}

// DeleteJob deletes a job through consensus
func (h *HAManager) DeleteJob(ctx context.Context, jobID, requestID string) error {
	cmd, err := BuildJobDeleteCommand(jobID, requestID)
	if err != nil {
		return err
	}

	_, err = h.consensus.Apply(ctx, cmd)
	return err
}

// AddCluster adds a cluster through consensus
func (h *HAManager) AddCluster(ctx context.Context, cluster *ClusterState, requestID string) error {
	cmd, err := BuildClusterAddCommand(cluster, requestID)
	if err != nil {
		return err
	}

	_, err = h.consensus.Apply(ctx, cmd)
	return err
}

// RemoveCluster removes a cluster through consensus
func (h *HAManager) RemoveCluster(ctx context.Context, clusterID, requestID string) error {
	cmd, err := BuildClusterRemoveCommand(clusterID, requestID)
	if err != nil {
		return err
	}

	_, err = h.consensus.Apply(ctx, cmd)
	return err
}

// ============================================================================
// STATE QUERIES (Read from local state machine)
// ============================================================================

// GetJob returns a job by ID
func (h *HAManager) GetJob(id string) (*JobState, bool) {
	return h.stateMachine.GetJob(id)
}

// GetJobs returns all jobs
func (h *HAManager) GetJobs() []*JobState {
	return h.stateMachine.GetJobs()
}

// GetJobsByUser returns jobs for a user
func (h *HAManager) GetJobsByUser(userID string) []*JobState {
	return h.stateMachine.GetJobsByUser(userID)
}

// GetCluster returns a cluster by ID
func (h *HAManager) GetCluster(id string) (*ClusterState, bool) {
	return h.stateMachine.GetCluster(id)
}

// GetClusters returns all clusters
func (h *HAManager) GetClusters() []*ClusterState {
	return h.stateMachine.GetClusters()
}

// GetHealthyClusters returns healthy clusters
func (h *HAManager) GetHealthyClusters() []*ClusterState {
	return h.stateMachine.GetHealthyClusters()
}

// ============================================================================
// CLUSTER MEMBERSHIP
// ============================================================================

// GetNodes returns all nodes in the cluster
func (h *HAManager) GetNodes() ([]*Node, error) {
	if h.consensus == nil {
		return nil, ErrShutdown
	}
	return h.consensus.GetNodes()
}

// AddNode adds a node to the cluster
func (h *HAManager) AddNode(ctx context.Context, node *Node) error {
	if h.consensus == nil {
		return ErrShutdown
	}
	return h.consensus.AddNode(ctx, node)
}

// RemoveNode removes a node from the cluster
func (h *HAManager) RemoveNode(ctx context.Context, nodeID NodeID) error {
	if h.consensus == nil {
		return ErrShutdown
	}
	return h.consensus.RemoveNode(ctx, nodeID)
}

// ============================================================================
// DISTRIBUTED LOCKING
// ============================================================================

// AcquireLock acquires a distributed lock
func (h *HAManager) AcquireLock(ctx context.Context, name string) (DistributedLock, error) {
	if h.consensus == nil {
		return nil, ErrShutdown
	}

	lockManager := h.consensus.GetLockManager()
	lock := lockManager.NewLock(name)

	if err := lock.Lock(ctx); err != nil {
		return nil, err
	}

	return lock, nil
}

// TryAcquireLock tries to acquire a distributed lock without blocking
func (h *HAManager) TryAcquireLock(ctx context.Context, name string) (DistributedLock, bool, error) {
	if h.consensus == nil {
		return nil, false, ErrShutdown
	}

	lockManager := h.consensus.GetLockManager()
	lock := lockManager.NewLock(name)

	acquired, err := lock.TryLock(ctx)
	if err != nil {
		return nil, false, err
	}

	if !acquired {
		return nil, false, nil
	}

	return lock, true, nil
}

// ============================================================================
// HEALTH MONITORING
// ============================================================================

// IsReady returns true if the HA manager is ready
func (h *HAManager) IsReady() bool {
	return h.isReady.Load()
}

// IsHealthy returns true if the HA manager is healthy
func (h *HAManager) IsHealthy() bool {
	return h.isHealthy.Load() && h.consensus != nil && h.consensus.IsHealthy()
}

// GetStats returns HA statistics
func (h *HAManager) GetStats() *HAStats {
	var consensusStats *ConsensusStats
	if h.consensus != nil {
		consensusStats = h.consensus.GetStats()
	}

	return &HAStats{
		NodeID:         h.config.NodeID,
		IsLeader:       h.IsLeader(),
		IsReady:        h.isReady.Load(),
		IsHealthy:      h.IsHealthy(),
		Uptime:         time.Since(h.startTime),
		ConsensusStats: consensusStats,
	}
}

// HAStats contains HA statistics
type HAStats struct {
	NodeID         NodeID          `json:"node_id"`
	IsLeader       bool            `json:"is_leader"`
	IsReady        bool            `json:"is_ready"`
	IsHealthy      bool            `json:"is_healthy"`
	Uptime         time.Duration   `json:"uptime"`
	ConsensusStats *ConsensusStats `json:"consensus_stats,omitempty"`
}

func (h *HAManager) healthMonitorLoop() {
	defer h.wg.Done()

	ticker := time.NewTicker(h.config.HealthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-h.shutdownCh:
			return
		case <-ticker.C:
			h.checkHealth()
		}
	}
}

func (h *HAManager) checkHealth() {
	wasHealthy := h.isHealthy.Load()
	isHealthy := h.consensus != nil && h.consensus.IsHealthy()
	h.isHealthy.Store(isHealthy)

	if wasHealthy != isHealthy && h.config.OnHealthChange != nil {
		h.config.OnHealthChange(isHealthy)
	}
}

// ============================================================================
// CALLBACKS FOR STATE MACHINE
// ============================================================================

// OnJobCreate sets callback for job creation
func (h *HAManager) OnJobCreate(fn func(*JobState)) {
	h.stateMachine.OnJobCreate(fn)
}

// OnJobUpdate sets callback for job updates
func (h *HAManager) OnJobUpdate(fn func(*JobState)) {
	h.stateMachine.OnJobUpdate(fn)
}

// OnJobDelete sets callback for job deletion
func (h *HAManager) OnJobDelete(fn func(string)) {
	h.stateMachine.OnJobDelete(fn)
}

// OnClusterAdd sets callback for cluster addition
func (h *HAManager) OnClusterAdd(fn func(*ClusterState)) {
	h.stateMachine.OnClusterAdd(fn)
}

// OnClusterRemove sets callback for cluster removal
func (h *HAManager) OnClusterRemove(fn func(string)) {
	h.stateMachine.OnClusterRemove(fn)
}

// ============================================================================
// LEADER-ONLY OPERATIONS WRAPPER
// ============================================================================

// LeaderOnly wraps a function to only execute on the leader
func (h *HAManager) LeaderOnly(fn func() error) error {
	if !h.IsLeader() {
		return ErrNotLeader
	}
	return fn()
}

// ForwardToLeader returns the leader address for forwarding requests
func (h *HAManager) ForwardToLeader() (string, error) {
	leader, err := h.GetLeader()
	if err != nil {
		return "", err
	}

	nodes, err := h.GetNodes()
	if err != nil {
		return "", err
	}

	for _, node := range nodes {
		if node.ID == leader {
			return fmt.Sprintf("%s:%d", node.Address, node.RPCPort), nil
		}
	}

	return "", ErrNoLeader
}

// ============================================================================
// GLOBAL SINGLETON
// ============================================================================

var (
	globalHA     *HAManager
	globalHAOnce sync.Once
	globalHAMu   sync.RWMutex
)

// SetGlobalHA sets the global HA manager
func SetGlobalHA(ha *HAManager) {
	globalHAMu.Lock()
	defer globalHAMu.Unlock()
	globalHA = ha
}

// GetGlobalHA returns the global HA manager
func GetGlobalHA() *HAManager {
	globalHAMu.RLock()
	defer globalHAMu.RUnlock()
	return globalHA
}

// IsGlobalLeader returns true if the global HA instance is the leader
func IsGlobalLeader() bool {
	ha := GetGlobalHA()
	if ha == nil {
		return false
	}
	return ha.IsLeader()
}

// GlobalLeaderOnly executes fn only if this node is the leader
func GlobalLeaderOnly(fn func() error) error {
	ha := GetGlobalHA()
	if ha == nil {
		return ErrShutdown
	}
	return ha.LeaderOnly(fn)
}
