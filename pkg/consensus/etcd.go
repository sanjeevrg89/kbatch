// Package consensus implements distributed consensus using etcd
// Provides leader election, distributed locking, and configuration
package consensus

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
)

// ============================================================================
// ETCD CONSENSUS IMPLEMENTATION
// ============================================================================

// EtcdConsensus implements Consensus using etcd
type EtcdConsensus struct {
	config *ClusterConfig
	client *clientv3.Client

	// Session management
	session     *concurrency.Session
	sessionLock sync.RWMutex

	// Leader election
	election *concurrency.Election
	isLeader atomic.Bool
	leaderID atomic.Value // stores NodeID

	// State machine
	stateMachine StateMachine

	// Lifecycle
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	shutdownCh chan struct{}

	// Callbacks
	mu sync.RWMutex
}

// NewEtcdConsensus creates a new etcd-based consensus implementation
func NewEtcdConsensus(config *ClusterConfig, sm StateMachine) (*EtcdConsensus, error) {
	if config == nil {
		config = DefaultClusterConfig()
	}

	if len(config.EtcdEndpoints) == 0 {
		return nil, fmt.Errorf("etcd endpoints required")
	}

	if config.NodeID == "" {
		return nil, fmt.Errorf("node ID required")
	}

	return &EtcdConsensus{
		config:       config,
		stateMachine: sm,
		shutdownCh:   make(chan struct{}),
	}, nil
}

// Start starts the consensus system
func (e *EtcdConsensus) Start(ctx context.Context) error {
	e.ctx, e.cancel = context.WithCancel(ctx)

	// Connect to etcd
	client, err := clientv3.New(clientv3.Config{
		Endpoints:   e.config.EtcdEndpoints,
		DialTimeout: e.config.EtcdDialTimeout,
	})
	if err != nil {
		return fmt.Errorf("failed to connect to etcd: %w", err)
	}
	e.client = client

	// Create session with TTL for leader lease
	ttl := int(e.config.LeaderLeaseTimeout.Seconds())
	if ttl < 5 {
		ttl = 5
	}

	session, err := concurrency.NewSession(client, concurrency.WithTTL(ttl))
	if err != nil {
		client.Close()
		return fmt.Errorf("failed to create etcd session: %w", err)
	}
	e.sessionLock.Lock()
	e.session = session
	e.sessionLock.Unlock()

	// Create election
	electionKey := e.config.EtcdPrefix + "/election"
	e.election = concurrency.NewElection(session, electionKey)

	// Register this node
	if err := e.registerNode(); err != nil {
		session.Close()
		client.Close()
		return fmt.Errorf("failed to register node: %w", err)
	}

	// Start leader election campaign
	e.wg.Add(1)
	go e.campaignLoop()

	// Start health monitoring
	e.wg.Add(1)
	go e.healthLoop()

	// Start session keepalive monitoring
	e.wg.Add(1)
	go e.sessionMonitor()

	return nil
}

// Stop stops the consensus system
func (e *EtcdConsensus) Stop(ctx context.Context) error {
	close(e.shutdownCh)
	e.cancel()

	// Resign leadership if we are the leader
	if e.isLeader.Load() {
		resignCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		e.election.Resign(resignCtx)
		cancel()
	}

	// Deregister node
	e.deregisterNode()

	// Wait for goroutines
	done := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
	}

	// Close session and client
	e.sessionLock.Lock()
	if e.session != nil {
		e.session.Close()
	}
	e.sessionLock.Unlock()

	if e.client != nil {
		e.client.Close()
	}

	return nil
}

// ============================================================================
// LEADERSHIP
// ============================================================================

// IsLeader returns true if this node is the leader
func (e *EtcdConsensus) IsLeader() bool {
	return e.isLeader.Load()
}

// GetLeader returns the current leader ID
func (e *EtcdConsensus) GetLeader() (NodeID, error) {
	if v := e.leaderID.Load(); v != nil {
		return v.(NodeID), nil
	}

	// Query etcd for current leader
	ctx, cancel := context.WithTimeout(e.ctx, 5*time.Second)
	defer cancel()

	resp, err := e.election.Leader(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get leader: %w", err)
	}

	if len(resp.Kvs) == 0 {
		return "", ErrNoLeader
	}

	leaderID := NodeID(resp.Kvs[0].Value)
	e.leaderID.Store(leaderID)
	return leaderID, nil
}

// WaitForLeader waits for a leader to be elected
func (e *EtcdConsensus) WaitForLeader(ctx context.Context) (NodeID, error) {
	// First check if we already have a leader
	if leader, err := e.GetLeader(); err == nil {
		return leader, nil
	}

	// Watch for leader changes
	watchCh := e.election.Observe(ctx)
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case resp, ok := <-watchCh:
			if !ok {
				return "", ErrNoLeader
			}
			if len(resp.Kvs) > 0 {
				leaderID := NodeID(resp.Kvs[0].Value)
				e.leaderID.Store(leaderID)
				return leaderID, nil
			}
		}
	}
}

// campaignLoop continuously campaigns for leadership
func (e *EtcdConsensus) campaignLoop() {
	defer e.wg.Done()

	for {
		select {
		case <-e.shutdownCh:
			return
		default:
		}

		// Campaign for leadership
		err := e.election.Campaign(e.ctx, string(e.config.NodeID))
		if err != nil {
			if e.ctx.Err() != nil {
				return // Shutting down
			}
			// Campaign failed, retry after a delay
			time.Sleep(time.Second)
			continue
		}

		// We became the leader
		e.isLeader.Store(true)
		e.leaderID.Store(e.config.NodeID)

		// Notify callback
		e.mu.RLock()
		if e.config.OnBecomeLeader != nil {
			go e.config.OnBecomeLeader()
		}
		e.mu.RUnlock()

		// Watch for leadership loss
		leaderCh := e.election.Observe(e.ctx)
		for resp := range leaderCh {
			if len(resp.Kvs) == 0 {
				// Leadership lost
				break
			}
			newLeader := NodeID(resp.Kvs[0].Value)
			if newLeader != e.config.NodeID {
				// Someone else became leader
				e.leaderID.Store(newLeader)
				break
			}
		}

		// We lost leadership
		e.isLeader.Store(false)

		// Notify callback
		e.mu.RLock()
		if e.config.OnBecomeFollower != nil {
			go e.config.OnBecomeFollower()
		}
		e.mu.RUnlock()
	}
}

// ============================================================================
// STATE MACHINE
// ============================================================================

// Apply applies a command to the replicated state machine
func (e *EtcdConsensus) Apply(ctx context.Context, cmd []byte) (interface{}, error) {
	return e.ApplyWithTimeout(ctx, cmd, 30*time.Second)
}

// ApplyWithTimeout applies a command with a timeout
func (e *EtcdConsensus) ApplyWithTimeout(ctx context.Context, cmd []byte, timeout time.Duration) (interface{}, error) {
	if !e.isLeader.Load() {
		return nil, ErrNotLeader
	}

	// Parse command
	var command Command
	if err := json.Unmarshal(cmd, &command); err != nil {
		return nil, fmt.Errorf("invalid command: %w", err)
	}

	// Create a transactional write to etcd for durability
	key := fmt.Sprintf("%s/log/%s", e.config.EtcdPrefix, command.RequestID)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Write to etcd
	_, err := e.client.Put(ctx, key, string(cmd))
	if err != nil {
		return nil, fmt.Errorf("failed to replicate command: %w", err)
	}

	// Apply to local state machine
	if e.stateMachine != nil {
		return e.stateMachine.Apply(cmd)
	}

	return nil, nil
}

// ============================================================================
// CLUSTER MEMBERSHIP
// ============================================================================

// AddNode adds a node to the cluster
func (e *EtcdConsensus) AddNode(ctx context.Context, node *Node) error {
	if !e.isLeader.Load() {
		return ErrNotLeader
	}

	key := fmt.Sprintf("%s/nodes/%s", e.config.EtcdPrefix, node.ID)
	data, err := json.Marshal(node)
	if err != nil {
		return fmt.Errorf("failed to marshal node: %w", err)
	}

	_, err = e.client.Put(ctx, key, string(data))
	if err != nil {
		return fmt.Errorf("failed to add node: %w", err)
	}

	return nil
}

// RemoveNode removes a node from the cluster
func (e *EtcdConsensus) RemoveNode(ctx context.Context, nodeID NodeID) error {
	if !e.isLeader.Load() {
		return ErrNotLeader
	}

	key := fmt.Sprintf("%s/nodes/%s", e.config.EtcdPrefix, nodeID)
	_, err := e.client.Delete(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to remove node: %w", err)
	}

	return nil
}

// GetNodes returns all nodes in the cluster
func (e *EtcdConsensus) GetNodes() ([]*Node, error) {
	ctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()

	prefix := fmt.Sprintf("%s/nodes/", e.config.EtcdPrefix)
	resp, err := e.client.Get(ctx, prefix, clientv3.WithPrefix())
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes: %w", err)
	}

	nodes := make([]*Node, 0, len(resp.Kvs))
	for _, kv := range resp.Kvs {
		var node Node
		if err := json.Unmarshal(kv.Value, &node); err != nil {
			continue
		}
		nodes = append(nodes, &node)
	}

	return nodes, nil
}

// registerNode registers this node in etcd
func (e *EtcdConsensus) registerNode() error {
	node := &Node{
		ID:        e.config.NodeID,
		Address:   e.config.NodeAddress,
		RPCPort:   e.config.RPCPort,
		State:     NodeStateFollower,
		LastSeen:  time.Now(),
		IsHealthy: true,
	}

	key := fmt.Sprintf("%s/nodes/%s", e.config.EtcdPrefix, e.config.NodeID)
	data, err := json.Marshal(node)
	if err != nil {
		return err
	}

	e.sessionLock.RLock()
	session := e.session
	e.sessionLock.RUnlock()

	// Use session lease so node is automatically removed if we die
	_, err = e.client.Put(e.ctx, key, string(data), clientv3.WithLease(session.Lease()))
	return err
}

// deregisterNode removes this node from etcd
func (e *EtcdConsensus) deregisterNode() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	key := fmt.Sprintf("%s/nodes/%s", e.config.EtcdPrefix, e.config.NodeID)
	e.client.Delete(ctx, key)
}

// ============================================================================
// HEALTH MONITORING
// ============================================================================

// IsHealthy returns true if the consensus system is healthy
func (e *EtcdConsensus) IsHealthy() bool {
	e.sessionLock.RLock()
	session := e.session
	e.sessionLock.RUnlock()

	if session == nil {
		return false
	}

	select {
	case <-session.Done():
		return false
	default:
		return true
	}
}

// GetStats returns consensus statistics
func (e *EtcdConsensus) GetStats() *ConsensusStats {
	nodes, _ := e.GetNodes()
	healthyCount := 0
	for _, n := range nodes {
		if n.IsHealthy {
			healthyCount++
		}
	}

	state := NodeStateFollower
	if e.isLeader.Load() {
		state = NodeStateLeader
	}

	leaderID, _ := e.GetLeader()

	return &ConsensusStats{
		NodeID:          e.config.NodeID,
		State:           state,
		LeaderID:        leaderID,
		ClusterSize:     len(nodes),
		HealthyNodes:    healthyCount,
		LastHeartbeat:   time.Now(),
		ElectionTimeout: e.config.ElectionTimeout,
	}
}

// healthLoop periodically updates node health
func (e *EtcdConsensus) healthLoop() {
	defer e.wg.Done()

	ticker := time.NewTicker(e.config.HeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-e.shutdownCh:
			return
		case <-ticker.C:
			e.updateHealth()
		}
	}
}

func (e *EtcdConsensus) updateHealth() {
	state := NodeStateFollower
	if e.isLeader.Load() {
		state = NodeStateLeader
	}

	node := &Node{
		ID:        e.config.NodeID,
		Address:   e.config.NodeAddress,
		RPCPort:   e.config.RPCPort,
		State:     state,
		LastSeen:  time.Now(),
		IsHealthy: true,
	}

	key := fmt.Sprintf("%s/nodes/%s", e.config.EtcdPrefix, e.config.NodeID)
	data, _ := json.Marshal(node)

	e.sessionLock.RLock()
	session := e.session
	e.sessionLock.RUnlock()

	if session != nil {
		ctx, cancel := context.WithTimeout(e.ctx, 5*time.Second)
		e.client.Put(ctx, key, string(data), clientv3.WithLease(session.Lease()))
		cancel()
	}
}

// sessionMonitor monitors the etcd session and recreates it if needed
func (e *EtcdConsensus) sessionMonitor() {
	defer e.wg.Done()

	for {
		e.sessionLock.RLock()
		session := e.session
		e.sessionLock.RUnlock()

		if session == nil {
			select {
			case <-e.shutdownCh:
				return
			case <-time.After(time.Second):
				continue
			}
		}

		select {
		case <-e.shutdownCh:
			return
		case <-session.Done():
			// Session expired, recreate it
			e.recreateSession()
		}
	}
}

func (e *EtcdConsensus) recreateSession() {
	ttl := int(e.config.LeaderLeaseTimeout.Seconds())
	if ttl < 5 {
		ttl = 5
	}

	for {
		select {
		case <-e.shutdownCh:
			return
		default:
		}

		session, err := concurrency.NewSession(e.client, concurrency.WithTTL(ttl))
		if err != nil {
			time.Sleep(time.Second)
			continue
		}

		e.sessionLock.Lock()
		e.session = session
		e.sessionLock.Unlock()

		// Recreate election with new session
		electionKey := e.config.EtcdPrefix + "/election"
		e.election = concurrency.NewElection(session, electionKey)

		// Re-register node
		e.registerNode()

		return
	}
}

// ============================================================================
// DISTRIBUTED LOCKING
// ============================================================================

// EtcdLockManager implements LockManager using etcd
type EtcdLockManager struct {
	client  *clientv3.Client
	session *concurrency.Session
	prefix  string
}

// NewEtcdLockManager creates a new etcd-based lock manager
func NewEtcdLockManager(client *clientv3.Client, session *concurrency.Session, prefix string) *EtcdLockManager {
	return &EtcdLockManager{
		client:  client,
		session: session,
		prefix:  prefix,
	}
}

// NewLock creates a new distributed lock
func (m *EtcdLockManager) NewLock(name string) DistributedLock {
	key := fmt.Sprintf("%s/locks/%s", m.prefix, name)
	return &EtcdLock{
		mutex: concurrency.NewMutex(m.session, key),
	}
}

// NewMutex creates a new mutex (same as NewLock for etcd)
func (m *EtcdLockManager) NewMutex(name string) DistributedLock {
	return m.NewLock(name)
}

// EtcdLock implements DistributedLock using etcd
type EtcdLock struct {
	mutex    *concurrency.Mutex
	isLocked atomic.Bool
}

// Lock acquires the lock
func (l *EtcdLock) Lock(ctx context.Context) error {
	if err := l.mutex.Lock(ctx); err != nil {
		return err
	}
	l.isLocked.Store(true)
	return nil
}

// TryLock tries to acquire the lock without blocking
func (l *EtcdLock) TryLock(ctx context.Context) (bool, error) {
	err := l.mutex.TryLock(ctx)
	if err != nil {
		if err == concurrency.ErrLocked {
			return false, nil
		}
		return false, err
	}
	l.isLocked.Store(true)
	return true, nil
}

// Unlock releases the lock
func (l *EtcdLock) Unlock(ctx context.Context) error {
	l.isLocked.Store(false)
	return l.mutex.Unlock(ctx)
}

// IsLocked returns true if the lock is held
func (l *EtcdLock) IsLocked() bool {
	return l.isLocked.Load()
}

// ============================================================================
// HELPERS
// ============================================================================

// GetLockManager returns a lock manager for the consensus
func (e *EtcdConsensus) GetLockManager() LockManager {
	e.sessionLock.RLock()
	session := e.session
	e.sessionLock.RUnlock()

	return NewEtcdLockManager(e.client, session, e.config.EtcdPrefix)
}

// WatchKey watches a key for changes
func (e *EtcdConsensus) WatchKey(ctx context.Context, key string) clientv3.WatchChan {
	fullKey := fmt.Sprintf("%s/%s", e.config.EtcdPrefix, key)
	return e.client.Watch(ctx, fullKey)
}

// WatchPrefix watches all keys with a prefix
func (e *EtcdConsensus) WatchPrefix(ctx context.Context, prefix string) clientv3.WatchChan {
	fullPrefix := fmt.Sprintf("%s/%s", e.config.EtcdPrefix, prefix)
	return e.client.Watch(ctx, fullPrefix, clientv3.WithPrefix())
}
