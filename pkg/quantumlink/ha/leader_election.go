// Package ha provides leader election for high availability
// This ensures only one QuantumLink controller is active at a time
package ha

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"go.uber.org/zap"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
)

// LeaderElection manages leader election for HA
type LeaderElection struct {
	mu              sync.RWMutex
	logger          *zap.Logger
	config          *LeaderConfig
	leaser          *leaderelection.LeaderElector
	leaderCallbacks *LeaderCallbacks

	// State
	isLeader        bool
	leaderCtx       context.Context
	leaderCancel    context.CancelFunc
}

// LeaderConfig holds leader election configuration
type LeaderConfig struct {
	// Lease configuration
	LeaseName       string `json:"lease_name" default:"quantumlink"`
	LeaseNamespace  string `json:"lease_namespace" default:"quantumhpc"`
	LeaseDuration   time.Duration `json:"lease_duration" default:"15s"`
	RenewDeadline   time.Duration `json:"renew_deadline" default:"10s"`
	RetryPeriod     time.Duration `json:"retry_period" default:"2s"`

	// Identity
	Identity        string `json:"identity"` // Pod name or hostname
}

// LeaderCallbacks contains callbacks for leader changes
type LeaderCallbacks struct {
	OnStartedLeading func(context.Context)
	OnStoppedLeading func()
	OnNewLeader      func(string)
}

// NewLeaderElection creates a new leader election manager
func NewLeaderElection(config *LeaderConfig, k8sClient kubernetes.Interface, callbacks *LeaderCallbacks, logger *zap.Logger) (*LeaderElection, error) {
	if config == nil {
		config = &LeaderConfig{}
	}

	if config.Identity == "" {
		// Use hostname as identity
		hostname, err := os.Hostname()
		if err != nil {
			return nil, fmt.Errorf("failed to get hostname: %w", err)
		}
		config.Identity = hostname
	}

	// Create resource lock for leader election
	lock := &resourcelock.LeaseLock{
		LeaseMeta: metav1.ObjectMeta{
			Name:      config.LeaseName,
			Namespace: config.LeaseNamespace,
		},
		Client: k8sClient.CoordinationV1(),
		LockConfig: resourcelock.ResourceLockConfig{
			Identity: config.Identity,
		},
	}

	// Create leader election config
	lec := &leaderelection.LeaderElectionConfig{
		Lock:            lock,
		LeaseDuration:   config.LeaseDuration,
		RenewDeadline:   config.RenewDeadline,
		RetryPeriod:     config.RetryPeriod,
		Callbacks: leaderelection.LeaderCallbacks{
			OnStartedLeading: func(ctx context.Context) {
				logger.Info("Became leader", zap.String("identity", config.Identity))
				if callbacks != nil && callbacks.OnStartedLeading != nil {
					callbacks.OnStartedLeading(ctx)
				}
			},
			OnStoppedLeading: func() {
				logger.Info("Stopped leading", zap.String("identity", config.Identity))
				if callbacks != nil && callbacks.OnStoppedLeading != nil {
					callbacks.OnStoppedLeading()
				}
			},
			OnNewLeader: func(identity string) {
				logger.Info("New leader elected",
					zap.String("leader", identity),
					zap.String("identity", config.Identity),
				)
				if callbacks != nil && callbacks.OnNewLeader != nil {
					callbacks.OnNewLeader(identity)
				}
			},
		},
	}

	le, err := leaderelection.NewLeaderElector(*lec)
	if err != nil {
		return nil, fmt.Errorf("failed to create leader elector: %w", err)
	}

	return &LeaderElection{
		config:          config,
		leaser:          le,
		leaderCallbacks: callbacks,
		logger:          logger.Named("leader_election"),
	}, nil
}

// Run starts the leader election
func (l *LeaderElection) Run(ctx context.Context) error {
	l.logger.Info("Starting leader election",
		zap.String("lease", l.config.LeaseName),
		zap.String("namespace", l.config.LeaseNamespace),
		zap.String("identity", l.config.Identity),
	)

	// Run leader election
	l.leaser.Run(ctx)
	return nil
}

// IsLeader returns whether this instance is the leader
func (l *LeaderElection) IsLeader() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.isLeader
}

// GetLeaderContext returns a context that is cancelled when leadership is lost
func (l *LeaderElection) GetLeaderContext() context.Context {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.leaderCtx != nil {
		return l.leaderCtx
	}
	return context.Background()
}
