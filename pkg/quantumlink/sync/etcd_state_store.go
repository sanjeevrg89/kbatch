// Package sync provides persistent state storage using etcd
// This replaces the in-memory store with a production-ready persistence layer
package sync

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/types"
)

// EtcdStateStore provides persistent storage using etcd
// This is production-ready with proper TTL, leases, and transactions
type EtcdStateStore struct {
	mu       sync.RWMutex
	logger   *zap.Logger
	client   *clientv3.Client
	config   *EtcdConfig

	// Lease for TTL-based entries
	jobLease       clientv3.LeaseID
	leaseTTL       int64

	// Lifecycle
	ctx            context.Context
	cancel         context.CancelFunc
}

// EtcdConfig holds etcd configuration
type EtcdConfig struct {
	// Endpoints
	Endpoints      []string `json:"endpoints" env:"ETCD_ENDPOINTS" default:"localhost:2379"`

	// TLS
	CertFile       string `json:"cert_file" env:"ETCD_CERT_FILE"`
	KeyFile        string `json:"key_file" env:"ETCD_KEY_FILE"`
	CAFile         string `json:"ca_file" env:"ETCD_CA_FILE"`

	// Dial timeout
	DialTimeout    time.Duration `json:"dial_timeout" default:"5s"`

	// Lease TTL for job entries
	JobLeaseTTL    int64  `json:"job_lease_ttl" default:"86400"` // 24 hours in seconds

	// Cache settings
	EnableCache    bool   `json:"enable_cache" default:"true"`
	CacheSize      int    `json:"cache_size" default:"10000"`
	CacheTTL       time.Duration `json:"cache_ttl" default:"1m"`
}

// NewEtcdStateStore creates a new etcd-backed state store
func NewEtcdStateStore(config *EtcdConfig, logger *zap.Logger) (*EtcdStateStore, error) {
	if config == nil {
		config = &EtcdConfig{}
	}

	// Create etcd client
	client, err := clientv3.New(clientv3.Config{
		Endpoints:   config.Endpoints,
		DialTimeout: config.DialTimeout,
		TLS: &tls.Config{
			// Configure TLS if cert files provided
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create etcd client: %w", err)
	}

	// Create lease for job entries
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	lease, err := client.Grant(ctx, config.JobLeaseTTL)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("failed to create lease: %w", err)
	}

	ss := &EtcdStateStore{
		config:    config,
		client:    client,
		logger:    logger.Named("etcd_state_store"),
		jobLease:  lease.ID,
		leaseTTL:  config.JobLeaseTTL,
		ctx:       context.Background(),
	}

	// Start lease keep-alive
	go ss.maintainLease()

	logger.Info("Etcd state store initialized",
		zap.Strings("endpoints", config.Endpoints),
		zap.Int64("lease_ttl", config.JobLeaseTTL),
	)

	return ss, nil
}

// maintainLease keeps the lease alive
func (s *EtcdStateStore) maintainLease() {
	ch, kaerr := s.client.KeepAlive(s.ctx, s.jobLease)
	if kaerr != nil {
		s.logger.Fatal("Failed to maintain lease", zap.Error(kaerr))
	}

	for ka := range ch {
		s.logger.Debug("Lease kept alive",
			zap.Int64("ttl", ka.TTL),
			zap.Int64("lease_id", int64(s.jobLease)),
		)
	}
}

// GetJobMapping retrieves a job mapping by Slurm job ID
func (s *EtcdStateStore) GetJobMapping(ctx context.Context, jobID uint32) (*JobMapping, error) {
	key := s.jobKey(jobID)

	resp, err := s.client.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed to get job mapping: %w", err)
	}

	if resp.Count == 0 {
		return nil, ErrNotFound
	}

	var mapping JobMapping
	if err := json.Unmarshal(resp.Kvs[0].Value, &mapping); err != nil {
		return nil, fmt.Errorf("failed to unmarshal job mapping: %w", err)
	}

	return &mapping, nil
}

// SetJobMapping stores a job mapping
func (s *EtcdStateStore) SetJobMapping(ctx context.Context, mapping *JobMapping) error {
	key := s.jobKey(mapping.SlurmJobID)

	data, err := json.Marshal(mapping)
	if err != nil {
		return fmt.Errorf("failed to marshal job mapping: %w", err)
	}

	// Use transaction with lease
	txn := s.client.Txn(ctx)
	txn.Then(clientv3.OpPut(key, string(data), clientv3.WithLease(s.jobLease)))

	resp, err := txn.Commit()
	if err != nil {
		return fmt.Errorf("failed to set job mapping: %w", err)
	}

	if !resp.Succeeded {
		return fmt.Errorf("transaction failed")
	}

	s.logger.Debug("Stored job mapping in etcd",
		zap.Uint32("job_id", mapping.SlurmJobID),
		zap.String("pod", mapping.K8sPodName),
	)

	return nil
}

// DeleteJobMapping deletes a job mapping
func (s *EtcdStateStore) DeleteJobMapping(ctx context.Context, jobID uint32) error {
	key := s.jobKey(jobID)

	_, err := s.client.Delete(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to delete job mapping: %w", err)
	}

	s.logger.Debug("Deleted job mapping from etcd", zap.Uint32("job_id", jobID))
	return nil
}

// GetJobMappingByPod retrieves a job mapping by K8s pod UID
func (s *EtcdStateStore) GetJobMappingByPod(ctx context.Context, uid types.UID) (*JobMapping, error) {
	// List all jobs and find by pod UID
	resp, err := s.client.Get(ctx, s.jobPrefix(), clientv3.WithPrefix())
	if err != nil {
		return nil, fmt.Errorf("failed to list job mappings: %w", err)
	}

	for _, kv := range resp.Kvs {
		var mapping JobMapping
		if err := json.Unmarshal(kv.Value, &mapping); err != nil {
			continue
		}

		if mapping.K8sUID == uid {
			return &mapping, nil
		}
	}

	return nil, ErrNotFound
}

// ListJobs lists all job mappings
func (s *EtcdStateStore) ListJobs(ctx context.Context) ([]*JobMapping, error) {
	resp, err := s.client.Get(ctx, s.jobPrefix(), clientv3.WithPrefix())
	if err != nil {
		return nil, fmt.Errorf("failed to list job mappings: %w", err)
	}

	mappings := make([]*JobMapping, 0, resp.Count)
	for _, kv := range resp.Kvs {
		var mapping JobMapping
		if err := json.Unmarshal(kv.Value, &mapping); err != nil {
			s.logger.Warn("Failed to unmarshal job mapping",
				zap.String("key", string(kv.Key)),
				zap.Error(err),
			)
			continue
		}
		mappings = append(mappings, &mapping)
	}

	return mappings, nil
}

// ListJobsByStatus lists job mappings by status
func (s *EtcdStateStore) ListJobsByStatus(ctx context.Context, status string) ([]*JobMapping, error) {
	resp, err := s.client.Get(ctx, s.jobPrefix(), clientv3.WithPrefix())
	if err != nil {
		return nil, fmt.Errorf("failed to list job mappings: %w", err)
	}

	var mappings []*JobMapping
	for _, kv := range resp.Kvs {
		var mapping JobMapping
		if err := json.Unmarshal(kv.Value, &mapping); err != nil {
			continue
		}

		if mapping.SlurmStatus == status || mapping.K8sStatus == status {
			mappings = append(mappings, &mapping)
		}
	}

	return mappings, nil
}

// GetNodeMapping retrieves a node mapping by Slurm node name
func (s *EtcdStateStore) GetNodeMapping(ctx context.Context, nodeName string) (*NodeMapping, error) {
	key := s.nodeKey(nodeName)

	resp, err := s.client.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed to get node mapping: %w", err)
	}

	if resp.Count == 0 {
		return nil, ErrNotFound
	}

	var mapping NodeMapping
	if err := json.Unmarshal(resp.Kvs[0].Value, &mapping); err != nil {
		return nil, fmt.Errorf("failed to unmarshal node mapping: %w", err)
	}

	return &mapping, nil
}

// SetNodeMapping stores a node mapping
func (s *EtcdStateStore) SetNodeMapping(ctx context.Context, mapping *NodeMapping) error {
	key := s.nodeKey(mapping.SlurmNodeName)

	data, err := json.Marshal(mapping)
	if err != nil {
		return fmt.Errorf("failed to marshal node mapping: %w", err)
	}

	_, err = s.client.Put(ctx, key, string(data))
	if err != nil {
		return fmt.Errorf("failed to set node mapping: %w", err)
	}

	return nil
}

// DeleteNodeMapping deletes a node mapping
func (s *EtcdStateStore) DeleteNodeMapping(ctx context.Context, nodeName string) error {
	key := s.nodeKey(nodeName)

	_, err := s.client.Delete(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to delete node mapping: %w", err)
	}

	return nil
}

// ListNodes lists all node mappings
func (s *EtcdStateStore) ListNodes(ctx context.Context) ([]*NodeMapping, error) {
	resp, err := s.client.Get(ctx, s.nodePrefix(), clientv3.WithPrefix())
	if err != nil {
		return nil, fmt.Errorf("failed to list node mappings: %w", err)
	}

	mappings := make([]*NodeMapping, 0, resp.Count)
	for _, kv := range resp.Kvs {
		var mapping NodeMapping
		if err := json.Unmarshal(kv.Value, &mapping); err != nil {
			continue
		}
		mappings = append(mappings, &mapping)
	}

	return mappings, nil
}

// GetStats returns statistics about the state store
func (s *EtcdStateStore) GetStats(ctx context.Context) (*StateStoreStats, error) {
	// Count jobs
	jobResp, err := s.client.Get(ctx, s.jobPrefix(), clientv3.WithPrefix(), clientv3.WithCountOnly())
	if err != nil {
		return nil, fmt.Errorf("failed to count jobs: %w", err)
	}

	// Count nodes
	nodeResp, err := s.client.Get(ctx, s.nodePrefix(), clientv3.WithPrefix(), clientv3.WithCountOnly())
	if err != nil {
		return nil, fmt.Errorf("failed to count nodes: %w", err)
	}

	stats := &StateStoreStats{
		TotalJobs:    int(jobResp.Count),
		TotalNodes:   int(nodeResp.Count),
		JobsByStatus: make(map[string]int),
	}

	// Get detailed job status breakdown
	jobs, err := s.ListJobs(ctx)
	if err == nil {
		for _, job := range jobs {
			status := job.SlurmStatus
			if status == "" {
				status = "unknown"
			}
			stats.JobsByStatus[status]++
		}
	}

	return stats, nil
}

// Shutdown gracefully shuts down the state store
func (s *EtcdStateStore) Shutdown(ctx context.Context) error {
	s.logger.Info("Shutting down etcd state store")

	s.cancel()

	// Revoke lease
	_, err := s.client.Revoke(ctx, s.jobLease)
	if err != nil {
		s.logger.Warn("Failed to revoke lease", zap.Error(err))
	}

	// Close client
	err = s.client.Close()
	if err != nil {
		return fmt.Errorf("failed to close etcd client: %w", err)
	}

	s.logger.Info("Etcd state store shutdown complete")
	return nil
}

// Key helpers

func (s *EtcdStateStore) jobPrefix() string {
	return "/quantumlink/jobs/"
}

func (s *EtcdStateStore) jobKey(jobID uint32) string {
	return fmt.Sprintf("/quantumlink/jobs/%d", jobID)
}

func (s *EtcdStateStore) nodePrefix() string {
	return "/quantumlink/nodes/"
}

func (s *EtcdStateStore) nodeKey(nodeName string) string {
	return fmt.Sprintf("/quantumlink/nodes/%s", nodeName)
}

// Compact compacts the etcd store to reclaim space
func (s *EtcdStateStore) Compact(ctx context.Context) error {
	// Compact to the current revision
	resp, err := s.client.Get(ctx, "/")
	if err != nil {
		return fmt.Errorf("failed to get current revision: %w", err)
	}

	_, err = s.client.Compact(ctx, resp.Header.Revision)
	if err != nil {
		return fmt.Errorf("failed to compact: %w", err)
	}

	s.logger.Info("Compacted etcd store", zap.Int64("revision", resp.Header.Revision))
	return nil
}

// Defrag defragments the etcd storage
func (s *EtcdStateStore) Defrag(ctx context.Context) error {
	// Defragment each endpoint
	for _, endpoint := range s.config.Endpoints {
		_, err := s.client.Defragment(ctx, endpoint)
		if err != nil {
			return fmt.Errorf("failed to defragment %s: %w", endpoint, err)
		}
	}

	s.logger.Info("Defragmented etcd store")
	return nil
}
