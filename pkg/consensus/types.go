// Package consensus implements distributed consensus for HA control plane
// Provides leader election, state replication, and automatic failover
package consensus

import (
	"context"
	"time"
)

// ============================================================================
// CORE TYPES
// ============================================================================

// NodeID uniquely identifies a node in the cluster
type NodeID string

// NodeState represents the state of a node
type NodeState string

const (
	NodeStateFollower  NodeState = "follower"
	NodeStateCandidate NodeState = "candidate"
	NodeStateLeader    NodeState = "leader"
	NodeStateShutdown  NodeState = "shutdown"
)

// Node represents a cluster member
type Node struct {
	ID        NodeID    `json:"id"`
	Address   string    `json:"address"`
	RPCPort   int       `json:"rpc_port"`
	State     NodeState `json:"state"`
	LastSeen  time.Time `json:"last_seen"`
	IsHealthy bool      `json:"is_healthy"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// ClusterConfig configures the consensus cluster
type ClusterConfig struct {
	// Node identity
	NodeID      NodeID
	NodeAddress string
	RPCPort     int

	// Cluster membership
	BootstrapPeers []string // Initial peers to connect to
	JoinExisting   bool     // Join existing cluster vs bootstrap new

	// Timing
	HeartbeatInterval   time.Duration // Leader heartbeat interval (default: 150ms)
	ElectionTimeout     time.Duration // Election timeout (default: 1-2s random)
	LeaderLeaseTimeout  time.Duration // How long leader lease is valid (default: 10s)
	SnapshotInterval    time.Duration // How often to snapshot state (default: 5m)

	// Storage
	DataDir        string // Directory for raft logs and snapshots
	RetainSnapshots int   // Number of snapshots to retain (default: 3)

	// etcd configuration (if using etcd backend)
	EtcdEndpoints   []string
	EtcdDialTimeout time.Duration
	EtcdPrefix      string // Key prefix in etcd (default: /quantum)

	// Callbacks
	OnBecomeLeader   func()
	OnBecomeFollower func()
	OnLeaderChange   func(newLeader NodeID)
}

// DefaultClusterConfig returns production-ready defaults
func DefaultClusterConfig() *ClusterConfig {
	return &ClusterConfig{
		HeartbeatInterval:   150 * time.Millisecond,
		ElectionTimeout:     time.Second,
		LeaderLeaseTimeout:  10 * time.Second,
		SnapshotInterval:    5 * time.Minute,
		RetainSnapshots:     3,
		EtcdDialTimeout:     5 * time.Second,
		EtcdPrefix:          "/quantum",
	}
}

// ============================================================================
// CONSENSUS INTERFACE
// ============================================================================

// Consensus is the main interface for distributed consensus
type Consensus interface {
	// Lifecycle
	Start(ctx context.Context) error
	Stop(ctx context.Context) error

	// Leadership
	IsLeader() bool
	GetLeader() (NodeID, error)
	WaitForLeader(ctx context.Context) (NodeID, error)

	// State machine
	Apply(ctx context.Context, cmd []byte) (interface{}, error)
	ApplyWithTimeout(ctx context.Context, cmd []byte, timeout time.Duration) (interface{}, error)

	// Cluster membership
	AddNode(ctx context.Context, node *Node) error
	RemoveNode(ctx context.Context, nodeID NodeID) error
	GetNodes() ([]*Node, error)

	// Health
	IsHealthy() bool
	GetStats() *ConsensusStats
}

// ConsensusStats contains cluster statistics
type ConsensusStats struct {
	NodeID          NodeID        `json:"node_id"`
	State           NodeState     `json:"state"`
	LeaderID        NodeID        `json:"leader_id"`
	Term            uint64        `json:"term"`
	CommitIndex     uint64        `json:"commit_index"`
	AppliedIndex    uint64        `json:"applied_index"`
	ClusterSize     int           `json:"cluster_size"`
	HealthyNodes    int           `json:"healthy_nodes"`
	LastContact     time.Time     `json:"last_contact"`
	SnapshotIndex   uint64        `json:"snapshot_index"`
	LastHeartbeat   time.Time     `json:"last_heartbeat"`
	ElectionTimeout time.Duration `json:"election_timeout"`
}

// ============================================================================
// STATE MACHINE
// ============================================================================

// StateMachine is the interface for the replicated state machine
type StateMachine interface {
	// Apply applies a command to the state machine
	Apply(cmd []byte) (interface{}, error)

	// Snapshot returns a snapshot of the current state
	Snapshot() ([]byte, error)

	// Restore restores state from a snapshot
	Restore(snapshot []byte) error
}

// Command types for the state machine
type CommandType string

const (
	CommandTypeJobCreate    CommandType = "job_create"
	CommandTypeJobUpdate    CommandType = "job_update"
	CommandTypeJobDelete    CommandType = "job_delete"
	CommandTypeClusterAdd   CommandType = "cluster_add"
	CommandTypeClusterRemove CommandType = "cluster_remove"
	CommandTypeQuotaUpdate  CommandType = "quota_update"
	CommandTypeConfigUpdate CommandType = "config_update"
)

// Command is a replicated command
type Command struct {
	Type      CommandType     `json:"type"`
	Key       string          `json:"key"`
	Value     []byte          `json:"value"`
	Timestamp time.Time       `json:"timestamp"`
	RequestID string          `json:"request_id"` // For idempotency
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// ============================================================================
// LEADER ELECTION
// ============================================================================

// LeaderElection handles leader election
type LeaderElection interface {
	// Campaign starts a leader election campaign
	Campaign(ctx context.Context) error

	// Resign resigns leadership
	Resign(ctx context.Context) error

	// Leader returns the current leader
	Leader() (NodeID, error)

	// IsLeader returns true if this node is the leader
	IsLeader() bool

	// WatchLeader watches for leader changes
	WatchLeader(ctx context.Context) (<-chan NodeID, error)
}

// ============================================================================
// DISTRIBUTED LOCK
// ============================================================================

// DistributedLock provides distributed locking
type DistributedLock interface {
	// Lock acquires the lock
	Lock(ctx context.Context) error

	// TryLock tries to acquire the lock without blocking
	TryLock(ctx context.Context) (bool, error)

	// Unlock releases the lock
	Unlock(ctx context.Context) error

	// IsLocked returns true if the lock is held by this node
	IsLocked() bool
}

// LockManager manages distributed locks
type LockManager interface {
	// NewLock creates a new distributed lock
	NewLock(name string) DistributedLock

	// NewMutex creates a new mutex (reentrant lock)
	NewMutex(name string) DistributedLock
}

// ============================================================================
// ERRORS
// ============================================================================

// ConsensusError is the base error type
type ConsensusError struct {
	Op      string
	Message string
	Err     error
}

func (e *ConsensusError) Error() string {
	if e.Err != nil {
		return e.Op + ": " + e.Message + ": " + e.Err.Error()
	}
	return e.Op + ": " + e.Message
}

func (e *ConsensusError) Unwrap() error {
	return e.Err
}

// Common errors
var (
	ErrNotLeader       = &ConsensusError{Op: "consensus", Message: "not the leader"}
	ErrNoLeader        = &ConsensusError{Op: "consensus", Message: "no leader elected"}
	ErrLeadershipLost  = &ConsensusError{Op: "consensus", Message: "leadership lost during operation"}
	ErrShutdown        = &ConsensusError{Op: "consensus", Message: "consensus is shut down"}
	ErrTimeout         = &ConsensusError{Op: "consensus", Message: "operation timed out"}
	ErrNodeNotFound    = &ConsensusError{Op: "consensus", Message: "node not found"}
	ErrAlreadyMember   = &ConsensusError{Op: "consensus", Message: "node is already a cluster member"}
	ErrNotMember       = &ConsensusError{Op: "consensus", Message: "node is not a cluster member"}
	ErrQuorumLost      = &ConsensusError{Op: "consensus", Message: "quorum lost"}
)
