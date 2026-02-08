// Package sync provides state storage for QuantumLink
// Stores mappings between Slurm and Kubernetes resources
package sync

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/types"
)

// StateStore stores and retrieves job and node mappings
type InMemoryStateStore struct {
	mu           sync.RWMutex
	logger       *zap.Logger
	config       *StateStoreConfig

	// In-memory storage (can be replaced with persistent store)
	jobMappings  map[uint32]*JobMapping
	nodeMappings map[string]*NodeMapping

	// Lifecycle
	ctx          context.Context
	cancel       context.CancelFunc
	wg           sync.WaitGroup
}

// StateStoreConfig holds state store configuration
type StateStoreConfig struct {
	// Persistence
	EnablePersistence bool          `json:"enable_persistence" default:"false"`
	PersistPath       string        `json:"persist_path" default:"/var/lib/quantumlink/state"`
	PersistInterval   time.Duration `json:"persist_interval" default:"1m"`

	// TTL
	EnableTTL         bool          `json:"enable_ttl" default:"true"`
	CompletedJobTTL   time.Duration `json:"completed_job_ttl" default:"24h"`
	FailedJobTTL      time.Duration `json:"failed_job_ttl" default:"7d"`

	// Metrics
	EnableMetrics     bool          `json:"enable_metrics" default:"true"`
}

// NewStateStore creates a new state store
func NewStateStore(config *StateStoreConfig, logger *zap.Logger) *InMemoryStateStore {
	if config == nil {
		config = &StateStoreConfig{}
	}

	ss := &InMemoryStateStore{
		config:       config,
		logger:       logger.Named("state_store"),
		jobMappings:  make(map[uint32]*JobMapping),
		nodeMappings: make(map[string]*NodeMapping),
		ctx:          context.Background(),
	}

	// Start background workers
	if config.EnablePersistence {
		ss.wg.Add(1)
		go ss.persistLoop()
	}

	if config.EnableTTL {
		ss.wg.Add(1)
		go ss.ttlLoop()
	}

	ss.logger.Info("State store initialized")
	return ss
}

// GetJobMapping retrieves a job mapping by Slurm job ID
func (s *InMemoryStateStore) GetJobMapping(ctx context.Context, jobID uint32) (*JobMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	mapping, exists := s.jobMappings[jobID]
	if !exists {
		return nil, ErrNotFound
	}

	// Return a copy to prevent external mutations
	copy := *mapping
	return &copy, nil
}

// SetJobMapping stores a job mapping
func (s *InMemoryStateStore) SetJobMapping(ctx context.Context, mapping *JobMapping) error {
	if mapping == nil {
		return fmt.Errorf("mapping cannot be nil")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Store a copy
	copy := *mapping
	s.jobMappings[mapping.SlurmJobID] = &copy

	s.logger.Debug("Stored job mapping",
		zap.Uint32("job_id", mapping.SlurmJobID),
		zap.String("pod", mapping.K8sPodName),
	)

	return nil
}

// DeleteJobMapping deletes a job mapping
func (s *InMemoryStateStore) DeleteJobMapping(ctx context.Context, jobID uint32) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.jobMappings, jobID)

	s.logger.Debug("Deleted job mapping", zap.Uint32("job_id", jobID))
	return nil
}

// GetJobMappingByPod retrieves a job mapping by K8s pod UID
func (s *InMemoryStateStore) GetJobMappingByPod(ctx context.Context, uid types.UID) (*JobMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, mapping := range s.jobMappings {
		if mapping.K8sUID == uid {
			copy := *mapping
			return &copy, nil
		}
	}

	return nil, ErrNotFound
}

// ListJobs lists all job mappings
func (s *InMemoryStateStore) ListJobs(ctx context.Context) ([]*JobMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	mappings := make([]*JobMapping, 0, len(s.jobMappings))
	for _, mapping := range s.jobMappings {
		copy := *mapping
		mappings = append(mappings, &copy)
	}

	return mappings, nil
}

// ListJobsByStatus lists job mappings by status
func (s *InMemoryStateStore) ListJobsByStatus(ctx context.Context, status string) ([]*JobMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var mappings []*JobMapping
	for _, mapping := range s.jobMappings {
		if mapping.SlurmStatus == status || mapping.K8sStatus == status {
			copy := *mapping
			mappings = append(mappings, &copy)
		}
	}

	return mappings, nil
}

// GetNodeMapping retrieves a node mapping by Slurm node name
func (s *InMemoryStateStore) GetNodeMapping(ctx context.Context, nodeName string) (*NodeMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	mapping, exists := s.nodeMappings[nodeName]
	if !exists {
		return nil, ErrNotFound
	}

	copy := *mapping
	return &copy, nil
}

// SetNodeMapping stores a node mapping
func (s *InMemoryStateStore) SetNodeMapping(ctx context.Context, mapping *NodeMapping) error {
	if mapping == nil {
		return fmt.Errorf("mapping cannot be nil")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	copy := *mapping
	s.nodeMappings[mapping.SlurmNodeName] = &copy

	s.logger.Debug("Stored node mapping",
		zap.String("slurm_node", mapping.SlurmNodeName),
		zap.String("k8s_node", mapping.K8sNodeName),
	)

	return nil
}

// DeleteNodeMapping deletes a node mapping
func (s *InMemoryStateStore) DeleteNodeMapping(ctx context.Context, nodeName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.nodeMappings, nodeName)

	s.logger.Debug("Deleted node mapping", zap.String("node_name", nodeName))
	return nil
}

// ListNodes lists all node mappings
func (s *InMemoryStateStore) ListNodes(ctx context.Context) ([]*NodeMapping, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	mappings := make([]*NodeMapping, 0, len(s.nodeMappings))
	for _, mapping := range s.nodeMappings {
		copy := *mapping
		mappings = append(mappings, &copy)
	}

	return mappings, nil
}

// GetStats returns statistics about the state store
func (s *InMemoryStateStore) GetStats(ctx context.Context) (*StateStoreStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := &StateStoreStats{
		TotalJobs:    len(s.jobMappings),
		TotalNodes:   len(s.nodeMappings),
		JobsByStatus: make(map[string]int),
	}

	for _, mapping := range s.jobMappings {
		status := mapping.SlurmStatus
		if status == "" {
			status = "unknown"
		}
		stats.JobsByStatus[status]++
	}

	return stats, nil
}

// GetPartitionACL gets ACL for a partition
func (s *InMemoryStateStore) GetPartitionACL(ctx context.Context, partition string) (*PartitionACL, error) {
	// TODO: Implement actual ACL lookup from persistent store
	return &PartitionACL{
		Partition:     partition,
		AllowedUsers:  []string{"*"},
		DeniedUsers:   []string{},
		AllowedGroups: []string{},
		DeniedGroups:  []string{},
	}, nil
}

// GetUserQuota gets user quota information
func (s *InMemoryStateStore) GetUserQuota(ctx context.Context, userID string) (*UserQuota, error) {
	// TODO: Implement actual quota lookup from persistent store
	return &UserQuota{
		UserID:         userID,
		AvailableGPUs:  100,
		MaxJobs:        100,
		RunningJobs:    5,
	}, nil
}

// GetUserUsage gets user resource usage
func (s *InMemoryStateStore) GetUserUsage(ctx context.Context, userID string) (*UserUsage, error) {
	// TODO: Implement actual usage lookup from persistent store
	return &UserUsage{
		UserID:       userID,
		CPUUsage:     10.5,
		FairShareCPU: 50.0,
	}, nil
}

// Shutdown gracefully shuts down the state store
func (s *InMemoryStateStore) Shutdown(ctx context.Context) error {
	s.logger.Info("Shutting down state store")

	s.cancel()

	// Wait for background workers
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		// Persist final state
		if s.config.EnablePersistence {
			s.persist()
		}
		s.logger.Info("State store shutdown complete")
		return nil
	case <-ctx.Done():
		return fmt.Errorf("timeout waiting for state store shutdown")
	}
}

// persistLoop periodically persists state to disk
func (s *InMemoryStateStore) persistLoop() {
	defer s.wg.Done()

	ticker := time.NewTicker(s.config.PersistInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.persist()
		case <-s.ctx.Done():
			return
		}
	}
}

// persist persists state to disk
func (s *InMemoryStateStore) persist() {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// TODO: Implement persistence to disk
	// For now, this is a no-op since we're using in-memory storage
	s.logger.Debug("State persisted (no-op)")
}

// ttlLoop periodically cleans up expired entries
func (s *InMemoryStateStore) ttlLoop() {
	defer s.wg.Done()

	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.cleanupExpired()
		case <-s.ctx.Done():
			return
		}
	}
}

// cleanupExpired removes expired job mappings
func (s *InMemoryStateStore) cleanupExpired() {
	s.mu.Lock()
	defer s.mu.Unlock()

	var expiredJobs []uint32

	for jobID, mapping := range s.jobMappings {
		var ttl time.Duration

		switch mapping.SlurmStatus {
		case "completed", "CANCELLED":
			ttl = s.config.CompletedJobTTL
		case "failed", "TIMEOUT", "FAILED":
			ttl = s.config.FailedJobTTL
		default:
			// Don't expire running/pending jobs
			continue
		}

		if time.Since(mapping.LastSync) > ttl {
			expiredJobs = append(expiredJobs, jobID)
		}
	}

	for _, jobID := range expiredJobs {
		delete(s.jobMappings, jobID)
		s.logger.Debug("Expired job mapping", zap.Uint32("job_id", jobID))
	}

	if len(expiredJobs) > 0 {
		s.logger.Info("Expired job mappings", zap.Int("count", len(expiredJobs)))
	}
}

// StateStoreStats holds state store statistics
type StateStoreStats struct {
	TotalJobs    int            `json:"total_jobs"`
	TotalNodes   int            `json:"total_nodes"`
	JobsByStatus map[string]int `json:"jobs_by_status"`
}

// PartitionACL represents access control list for a partition
type PartitionACL struct {
	Partition     string   `json:"partition"`
	AllowedUsers  []string `json:"allowed_users"`
	DeniedUsers   []string `json:"denied_users"`
	AllowedGroups []string `json:"allowed_groups"`
	DeniedGroups  []string `json:"denied_groups"`
}

// UserQuota represents user quota information
type UserQuota struct {
	UserID        string `json:"user_id"`
	AvailableGPUs int64  `json:"available_gpus"`
	MaxJobs       int    `json:"max_jobs"`
	RunningJobs   int    `json:"running_jobs"`
}

// UserUsage represents user resource usage
type UserUsage struct {
	UserID       string  `json:"user_id"`
	CPUUsage     float64 `json:"cpu_usage"`
	FairShareCPU float64 `json:"fair_share_cpu"`
}

// PersistentStateStore is a persistent implementation using a database
// This is a placeholder for a future implementation using etcd, Redis, or PostgreSQL
type PersistentStateStore struct {
	mu     sync.RWMutex
	logger *zap.Logger
	config *StateStoreConfig

	// Database connection
	// db *sql.DB or *redis.Client or etcd.Client
}

// NewPersistentStateStore creates a new persistent state store
func NewPersistentStateStore(config *StateStoreConfig, logger *zap.Logger, dsn string) (*PersistentStateStore, error) {
	// TODO: Implement persistent store
	return nil, fmt.Errorf("persistent state store not yet implemented")
}

// EventBus is a simple in-memory event bus
type InMemoryEventBus struct {
	mu        sync.RWMutex
	logger    *zap.Logger
	subscribers map[string][]func(event interface{})
}

// NewInMemoryEventBus creates a new in-memory event bus
func NewInMemoryEventBus(logger *zap.Logger) *InMemoryEventBus {
	return &InMemoryEventBus{
		logger:      logger.Named("event_bus"),
		subscribers: make(map[string][]func(event interface{})),
	}
}

// Publish publishes an event to a topic
func (b *InMemoryEventBus) Publish(topic string, event interface{}) error {
	b.mu.RLock()
	handlers, exists := b.subscribers[topic]
	b.mu.RUnlock()

	if !exists {
		return nil
	}

	for _, handler := range handlers {
		go func(h func(event interface{})) {
			defer func() {
				if r := recover(); r != nil {
					b.logger.Error("Event handler panicked",
						zap.String("topic", topic),
						zap.Any("panic", r),
					)
				}
			}()
			h(event)
		}(handler)
	}

	return nil
}

// Subscribe subscribes to events on a topic
func (b *InMemoryEventBus) Subscribe(topic string, handler func(event interface{})) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.subscribers[topic] = append(b.subscribers[topic], handler)

	b.logger.Debug("Subscribed to topic",
		zap.String("topic", topic),
		zap.Int("subscribers", len(b.subscribers[topic])),
	)

	return nil
}
